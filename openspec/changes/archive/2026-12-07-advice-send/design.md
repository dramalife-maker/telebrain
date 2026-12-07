## Context

- user client（`services/userclient`、`domain/userclient`）目前只讀：收訊息、對話列表、話題名稱、下載文件與照片，沒有發送能力。`domain/userclient` 已有 `FloodWaitError{Seconds}`。
- 建議資料在 `inbox_advice_batches`，輸入訊息在 `inbox_advice_inputs`（`source_chat_id`、`source_thread_key`、`source_message_id`），討論紀錄在 `inbox_advice_messages`（role 只有 `user`／`brain`）。
- 重新評估由「擁有者在來源聊天的回覆」觸發（`inbox-proactive-advice`「Re-evaluation of sent Advice after operator replies」）。手動代發是擁有者本人的回覆，照常觸發重新評估。
- 擁有者限制：測試與驗收不得真的對 Telegram 發訊，也不得測限流；全部用假的 Sender 與注入錯誤。

## Decisions

### Sender

`domain/userclient` 新增：

```go
type Sender interface {
    // SendText 以擁有者帳號在 chatID（有 topicID 時在該話題）送出 text，回覆 replyTo（0 表示不回覆），回傳新訊息 id。
    SendText(ctx context.Context, chatID int64, topicID *int, replyTo int64, text string) (int64, error)
}
type PeerFloodError struct{}
```

- `services/userclient` 用既有連線實作，把 Telegram 的 `FLOOD_WAIT_n` 轉成 `FloodWaitError`、`PEER_FLOOD` 轉成 `PeerFloodError`。
- user client 未設定或未連線時回傳既有的未就緒錯誤。

### 發送紀錄表（dev:dba 已審）

```sql
CREATE TABLE IF NOT EXISTS inbox_advice_outbound (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  advice_id INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL,
  origin TEXT NOT NULL CHECK (origin IN ('manual','auto')),
  origin_kind TEXT NOT NULL CHECK (origin_kind IN ('draft','question')),
  text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 4096),
  chat_id INTEGER NOT NULL,
  thread_key TEXT NOT NULL DEFAULT '',
  reply_to_message_id INTEGER,
  telegram_message_id INTEGER,
  status TEXT NOT NULL CHECK (status IN ('pending','sent','failed','rejected')),
  error TEXT,
  idempotency_key TEXT,
  created_at TEXT NOT NULL CHECK (length(created_at)=25 AND created_at LIKE '____-__-__ __:__:__+08:00'),
  CHECK (status <> 'sent' OR telegram_message_id IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS idx_inbox_advice_outbound_advice ON inbox_advice_outbound (advice_id, id);
CREATE INDEX IF NOT EXISTS idx_inbox_advice_outbound_rate ON inbox_advice_outbound (origin, status, created_at);
CREATE INDEX IF NOT EXISTS idx_inbox_advice_outbound_chat ON inbox_advice_outbound (chat_id, telegram_message_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_inbox_advice_outbound_idem ON inbox_advice_outbound (idempotency_key) WHERE idempotency_key IS NOT NULL;
```

- `created_at` 由 Go 以 repo 慣用的 `stamp(now)` 寫入（台灣時間 `+08:00`），不設 DEFAULT。所有值帶相同 offset，字串比較就等於時間比較。
- `advice_id` 用 `ON DELETE SET NULL`：建議被保留期清掉後，發送紀錄（限流計數與稽核）仍保留。
- `origin = 'auto'` 與 `status = 'rejected'` 是給自動詢問用的，本變更只寫 `manual` 的 `pending`／`sent`／`failed`。
- `error` 與日誌只放錯誤代碼，不放訊息內容。
- 依專案慣例用新的 migration 檔，schema.sql 不改。同步更新 `docs/design/go-inbox-db.md`。

### 回覆對象

- 這則建議的 `inbox_advice_inputs` 裡，來自對方（不是擁有者本人）的訊息中 `source_message_id` 最大的那則。
- 找不到時不回覆（`replyTo = 0`）。
- 目的地是建議的 `source_chat_id`。`source_thread_key` 是話題時傳話題 id。

### 送出流程

1. 檢查功能開關、建議狀態（`status = 'sent'`、未略過、未解決）、內容（trim 後非空、≤4096 字、不含 `[請填入`）。
2. 先寫一筆 outbound（`pending`），再呼叫 `SendText`。先寫 pending，是為了讓收件匣擷取在 Telegram 更新比回傳早到時，也能認出這則是代發的；自動詢問依賴這一點。
3. 成功：把那筆改成 `sent` 並填入 Telegram 訊息 id；回 `{ok, message_id}`。
4. 失敗：改成 `failed` 並記錄錯誤代碼；回錯誤。啟動時，超過 5 分鐘仍是 `pending` 的改成 `failed`。
   - `FloodWaitError` → 429「Telegram 要求暫緩 N 秒再送」。
   - `PeerFloodError` → 429「Telegram 暫時限制這個帳號發訊，請稍後再試」。
   - 未就緒 → 503「個人帳號未連線」。
   - 其他錯誤 → 502「送出失敗」，詳細寫日誌。

送出不經過 AI，內容就是擁有者在確認框裡最後看到、可能改過的文字。

### 防重送與本機濫用（安全審查）

- **防重送**：請求帶 `idempotency_key`，由前端在每次打開確認框時產生一個 UUID。同一個 key 第二次送來時，直接回第一次的結果，不重送。
- **限制本機呼叫**：只有在瀏覽器裡、擁有者自己按「確認送出」才該送得出去。本機的 AI session（主聊天的 Claude 可能有 shell）不能直接 `curl` 這個 API。控制台的 send 路由：
  - 必須有 `Origin` 標頭，而且完全等於控制台的 origin；沒有 `Origin` 一律拒絕。
  - 必須帶 `X-Telebrain-Send-Token`。這個 token 每次啟動隨機產生，只透過控制台頁面的設定讀取（同源）交給前端，不放進任何 agent 的 prompt、briefing 或 MCP 工具。
  
  Mini App 路由照舊用通行證。這不是完整防線（能讀本機檔案的程式本來就能拿到 user client 的 session），只是讓「被誘導的 AI 順手呼叫 API」這條路走不通。

### 討論紀錄

- `GET /api/inbox/advice/{id}/thread` 多回傳 `outbound`：每筆有 `origin`、`origin_kind`、`text`、`status`、`created_at`、目的地顯示名稱。
- 畫面依時間把 outbound 與討論訊息合併排序：
  - 手動送出顯示「你代發」。
  - 自動詢問顯示「助理代問」。
  - 失敗的顯示紅字「未送出：原因」。
- 建議討論的助手在下一則討論回合時，會看到「已代發：〈內容〉」的摘要，讓 AI 知道問過什麼：把最近的 outbound 加進討論 prompt 的上下文，標成擁有者已送出的內容。

### 畫面

- 只有 `features.advice_send` 開啟時，才在回覆草稿卡片顯示「送出」、在每題待釐清問題顯示「代問」。設定在 `/api/status` 或既有設定讀取裡提供給前端。
- 確認框內容：
  - 黃色目的地說明：聊天名稱與 chat id、話題名稱、被回覆訊息的前 60 字。聊天名稱是對方可以改的，所以一併顯示 id。
  - 可以編輯的文字框。
  - 「取消」與藍色「確認送出」。
- 送出中停用按鈕。成功後關閉，提示「已送出」並刷新討論。失敗則在確認框內顯示錯誤、保留文字。
- 「代問」預填該題文字。「送出」預填目前的回覆草稿（含已採用的提議）。
- 草稿含 `[請填入` 時「送出」停用，提示「有 n 處 [請填入…] 還沒填，填好才能送出」。確認框裡改到沒有 `[請填入` 後才能確認。
- 手機 Mini App 有同樣的按鈕；確認框是 bottom sheet。

### 設定頁

「實驗功能」區塊新增開關「建議一鍵代發」，說明文字照原型。

## Implementation Contract

- **行為**：見 `advice-send` spec。
- **介面／資料**：
  - `features.advice_send`
  - `Sender` 介面與兩個錯誤型別
  - `inbox_advice_outbound` 表
  - `POST /api/inbox/advice/{id}/send`、thread 的 `outbound`
  - Mini App 路由
- **失敗模式**：每次送出（成功或失敗）都留紀錄；限流回 429，不自動重試。
- **驗收**（全部用假的 Sender，**不得連真的 Telegram**）：
  - migration 測試（暫存 DB）
  - Sender 錯誤轉換單元測試（用 Telegram RPC 錯誤字串樣本）
  - 送出命令與 controller 測試：成功、各種拒絕、限流、未就緒
  - 回覆對象選擇測試
  - `scripts/test-views.cjs` 與 `scripts/test-mini.cjs`：按鈕顯示條件、確認框、placeholder 停用、成功／失敗
  - 契約測試（`GOWORK=off`）：用假 user client 驗證 API
- **範圍**：在內是上述；不在內是自動詢問、Telegram 端送出。

## Risks / Trade-offs

- [誤送] → 每次都有確認框，顯示目的地與回覆對象。
- [帳號被限] → 只手動、一次一則；限流明確回報，不重試。
- [送出內容含提示注入產生的文字] → 草稿由 AI 產生，但送出前一定經過擁有者在確認框裡閱讀與確認。

## Migration Plan

- 新 migration 建表，可重跑（`CREATE TABLE IF NOT EXISTS`）；執行前照例自動備份。回滾：表保留無害。
