## Context

- `advice-send` 提供：
  - `Sender.SendText`，以及 `FloodWaitError`、`PeerFloodError`。
  - `inbox_advice_outbound` 表，`origin` 可以是 `auto`，`status` 可以是 `rejected`。
  - thread API 的 `outbound`。
- 建議分析與重新評估在 `services/inbox`，週期由收件匣 runtime 的 tick 驅動。`ContentFingerprint(result_json)` 可以判斷卡片內容是否改變。
- 隔離分析：`services/agent` 的 `IsolatedTurn{Analysis: true}`。ClaudeCode 在 `advice-analysis-tool-lockdown` 之後沒有任何工具；Codex 用既有的隔離旗標。
- 收件匣擷取會記錄擁有者在來源聊天的發言（Operator）。重新評估依此觸發。
- Telegram 主話題通知與按鈕回呼已有授權機制（`inbox-proactive-advice`「Telegram button callbacks are authorized」）。
- 擁有者限制：測試與驗收不得真的發訊或測限流。

## Decisions

### 設定

- `features.advice_auto_ask bool`，預設 false。
- `InboxWhitelistEntry` 加 `AllowAutoAsk bool \`json:"allow_auto_ask,omitempty"\``，預設 false。DM 與群組白名單都有這個欄位。
- `features.advice_auto_ask` 存在 app_settings。白名單實際上是 `inbox_whitelist` 資料表（`chat_id`, `kind`, `label`），所以 `allow_auto_ask` 在同一支 migration 以 `INTEGER NOT NULL DEFAULT 0` 加欄，SettingsRepository 一併讀寫（五號實作時查證後調整）。擁有者已同意新增。

### 每張卡片的狀態（dev:dba 已審）

```sql
ALTER TABLE inbox_advice_batches ADD COLUMN auto_ask_fingerprint TEXT; -- 最近一次嘗試時的 ContentFingerprint
```

- 欄位用 `ensureColumns` 加。「已嘗試」的判斷：`auto_ask_fingerprint` 等於目前內容的指紋。
- 每張卡片的自動送出次數不另存欄位，從 outbound 算：`advice_id = ? AND origin = 'auto' AND status = 'sent'`。
- 上限查詢的參數都用 `stamp()` 字串，會走 `(origin, status, created_at)` 索引：

```sql
-- 今日（台灣）
WHERE origin='auto' AND status='sent' AND created_at >= ? /*今天 00:00:00+08:00*/ AND created_at < ? /*明天 00:00:00+08:00*/
-- 每聊天 60 分鐘
WHERE origin='auto' AND status='sent' AND chat_id=? AND created_at > ? /*stamp(now-60m)*/
-- 間隔 60 秒
SELECT MAX(created_at) FROM inbox_advice_outbound WHERE origin='auto' AND status='sent'
```

### 符合條件（每次 tick 檢查）

一張建議要同時符合以下全部條件才會自動詢問：

1. `features.advice_auto_ask` 為 true。
2. 來源聊天在白名單中，而且 `allow_auto_ask` 為 true。
3. 建議 `status = 'sent'`，沒有略過、沒有解決。
4. `kind = 'action'`，而且至少有一題非空白、而且沒有答案（`answers_json` 以題號從 0 起為鍵，非空白才算答案）的待釐清問題。所有題目都已回答就不符合條件。
4a. 沒有加入待辦（`todo_ref` 為 NULL），也沒有從這張卡片記下過任何記憶（沒有 `memories.source_advice_id` 指向它）。這條跟時間無關：即使之後內容被重新評估更新，只要曾經加入待辦或記下過，就永遠不自動詢問，因為擁有者已經知道這件事。擁有者手動按「代發」不受影響（擁有者 2026-12-06 決定）。
5. 這張卡片的自動送出次數 < 3。另外排除兩種情況，避免和機器人互問：對方最後一則訊息來自機器人帳號（擷取資料有 bot 標記時）；這則建議的輸入裡有以「（助理代問）」開頭的訊息。
6. `auto_ask_fingerprint` 不等於目前指紋。
7. 距離「目前內容產生的時間」已經超過 10 分鐘。這個時間取建議送出時間與最近一次重新評估更新時間中較晚的一個。
8. 這段時間內擁有者沒有任何介入，包括：
   - 略過、加入待辦、記下來、切換類型、採用或保留提議、討論發訊、手動代發。
   - 在該聊天以本人發言（自動代發的訊息不算）。

   做法：以這張建議目前內容產生之後，是否存在這些事件的時間戳或紀錄來判斷。
   - 「內容產生時間」取以下兩者中較晚的一個：`sent_at`；這則建議在 `inbox_advice_inputs` 裡最新一筆的 `created_at`（重新評估認領新訊息時會寫入）。
   - 改類型、採用提議、保留提議這三種操作只會動到 `updated_at`，但 `updated_at` 也會被其他寫入改到，不能拿來判斷。所以同一支 migration 另加 `inbox_advice_batches.owner_acted_at TEXT`（可為 NULL），只由 SetKind、AdoptDraft、ClearProposal 寫入。
   - 其他介入都用既有資料判斷：
     - 討論裡的 user 訊息
     - 手動代發的 outbound
     - dismiss／resolved
     - `todo_ref`
     - `memories.source_advice_id`
     - 擷取到的擁有者本人發言
9. 每天、每聊天每小時、間隔 60 秒三項上限都沒超過。

每次 tick 最多處理 1 張，依建議 id 由小到大。

### 產生與檢查

1. **先標記已嘗試**：在同一交易內寫入 `auto_ask_fingerprint = 目前指紋`，確保之後任何失敗都不會重試。
2. **產生問題（安全審查後改為不傳入第 1 題）**：開一次 `IsolatedTurn{Analysis: true}`。
   - prompt 只包含這則建議的輸入快照（標示為不受信任的參考資料），請它從對話本身找出最需要釐清的一件事，產生一句繁體中文提問，只輸出那一句。
   - **不傳入分析產生的待釐清問題**：那是看過其他聊天摘要的分析寫的，可能已經混入別的聊天的資訊。
   - 不放 open suggestion list，也不放其他聊天或記憶的內容。
3. **硬性檢查**（domain 函式，可以單元測試）：先做 Unicode NFKC 正規化並 trim，再全部要符合：
   - 1 到 120 字。
   - 只允許這些字元：
     - 中日韓文字
     - 全形標點 `，、。？！「」（）`
     - 半形空白
     - 最多 20 個拉丁字母
   
   其他字元一律拒絕，因此自動擋掉零寬字元、雙向控制字元、`@`／`＠`／`﹫`、網址與網域符號、數字、表情符號與圈號數字。
   - 不能有連續 3 個以上的中文數字（〇零一二三四五六七八九十百千萬億兩壹貳參肆伍陸柒捌玖拾佰仟）。
   - 正規化後問號恰好 1 個，而且在結尾。
   - 不能有換行（U+000A、U+000D、U+2028、U+2029）。
4. **檢查不合格或重寫失敗**：
   - 寫一筆 outbound：`origin = 'auto'`、`status = 'rejected'`，原因只記代碼（例如 `digits`、`chars`、`question_mark`、`length`、`rewrite_failed`），不寫 Telegram 訊息 id。outbound 的 `text` 存重寫結果，供擁有者在卡片上查看；日誌不記文字。
   - 立刻通知擁有者，附建議編號與原因，不附重寫後的文字。
   - 不送出。
5. **通過**：
   - 送出前**重新讀一次** `features.advice_auto_ask`，已經關掉就不送（記為 `rejected`、原因 `paused`）。
   - 文字是「（助理代問）」加上重寫後的問題。
   - 用 `advice-send` 相同的方式送出：回覆對方最後一則訊息，話題也相同。
   - 成功時寫 outbound（`auto`、`sent`、訊息 id），`auto_ask_count + 1`。
6. **發送失敗**：
   - 寫 outbound（`auto`、`failed`）。
   - 遇到 `FloodWaitError` 或 `PeerFloodError`：把 `features.advice_auto_ask` 存為 false（照一般設定儲存流程，即時生效）並立刻通知「自動詢問已暫停」。
   - 其他錯誤只通知一次。

### 代發訊息不算擁有者發言

收件匣擷取擁有者訊息時，先查 `inbox_advice_outbound`：同一個 `chat_id`、`telegram_message_id`，而且 `origin = 'auto'`。符合的話：

- 不當成擁有者回覆。
- 不觸發重新評估。
- 不算擁有者介入。

**送出與記錄之間的競態**：Telegram 的更新可能比 `SendText` 回傳更早到。`advice-send` 已經在送出前寫入 `pending` 紀錄。擷取到擁有者訊息、而 outbound 還沒有對應的訊息 id 時，用以下條件比對：

- 同一個聊天。
- 存在 `origin = 'auto'`、`status = 'pending'` 的紀錄。
- 訊息文字等於那筆的 `text`。

符合就視為代發。用決定性測試涵蓋「更新先到、回傳後到」的順序。

### 通知

**每小時彙整**：每個整點（台灣時區），如果上一小時有自動送出的訊息，就送一則到主話題：

- 每筆列出聊天名稱、問題、建議編號、`n/3`。
- 附上今天的累計數 `x/50`。
- inline 按鈕「⏸ 暫停自動詢問」：
  - 回呼資料是固定的動作代碼，不帶參數。
  - 只接受 `from.id` 等於擁有者 id 的按下，沿用既有授權。
  - 按下後把 `features.advice_auto_ask` 存為 false，並回覆「已暫停自動詢問」。
  - 重複按下的結果相同。

**立刻通知**：檢查不合格、其他發送失敗、自動暫停，每件事只通知一次。前兩種附同一顆暫停按鈕；自動暫停的通知不附按鈕，因為已經停了。

### 畫面

- 卡片標題列：自動送出次數 > 0 時顯示青色「已代問 n/3」。`GET /api/inbox` 的每則建議多一個 `auto_ask_count` 欄位，值從 outbound 計算。
- 討論紀錄：`advice-send` 已經把 outbound 依時間列出，`auto` 的顯示「助理代問」，`rejected` 的顯示「未自動送出：原因」。
- 設定頁「實驗功能」：「自動詢問」開關與說明，下方紅色警示（文字照原型）。
- 收件匣白名單每一列加「允許自動詢問」勾選。`features.advice_auto_ask` 為 false 時勾選呈灰色，但仍可以設定。
- 手機 Mini App：卡片顯示「已代問 n/3」，討論紀錄同上，設定不在手機上。

## Implementation Contract

- **行為**：見 `advice-auto-ask` spec。
- **介面／資料**：
  - `features.advice_auto_ask`、`allow_auto_ask`。
  - 兩個新欄位。
  - `GET /api/inbox` 多 `auto_ask_count`。
  - 彙整通知與暫停按鈕。
- **失敗模式**：任何失敗都已經先標記為嘗試過，不重試；限流時自動關閉功能。
- **驗收**（全部用假的 Sender、假的隔離 turn、注入錯誤與可控時間，**不得連真的 Telegram**）：
  - domain：問題檢查表格測試，以及符合條件判斷（逐條件反例）。
  - 服務：
    - 送出成功。
    - 檢查不合格只嘗試一次，下一次 tick 不再嘗試。
    - 內容改變後再嘗試。
    - 3 次上限。
    - 每天 50、每聊天每小時 6、間隔 60 秒的上限。
    - FLOOD_WAIT 與 PEER_FLOOD 會關閉功能並通知。
    - 擁有者介入後不再自動詢問。
    - 代發訊息不觸發重新評估，包含「更新先到」的競態。
    - 每小時彙整的內容。
    - 暫停按鈕的授權與效果。
  - `scripts/test-views.cjs`／`test-mini.cjs`：已代問標示、助理代問紀錄、設定與白名單勾選。
  - 契約測試（`GOWORK=off`）：假 user client。
- **範圍**：在內是上述；不在內是自動回答、可調上限。

## Risks / Trade-offs

- **提示注入誘導送出敏感內容** → 產生問題的 session 只看得到這段對話；字元白名單擋掉網址、@、數字與隱藏字元；只送單一短問句；只在擁有者勾選的聊天啟用。
- **把別的聊天的資訊外流** → 產生問題的 prompt 不含 open suggestion list、分析產生的問題或其他來源。
- **群組裡任何成員都能影響問題內容** → 設定頁警示文字註明這點，建議只在信任的聊天或私訊開啟。安全審查另外建議加「每聊天每天 N 則」上限，擁有者 2026-12-06 決定先不加，上線後看實際狀況再決定。
- **帳號被限** → 上限、60 秒間隔、限流時自動停；只在既有群組回覆。
- **兩個機器人互相問答** → 每張卡片最多 3 次，內容沒變不重試，對方回覆後要經過 10 分鐘等待與重新評估。
- **擁有者在外不知情** → 每小時彙整，異常立刻通知，有一鍵全停按鈕。

## Migration Plan

- 新 migration 只加欄位；執行前照例自動備份。回滾：欄位保留無害，功能預設關閉。
