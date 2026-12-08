## Context

- 記憶：`memories`（domain/memory/memory.go:59-67）有 title（1–60）、tag（1–30）、expires_at、source_advice_id；`Scope` 是 bot 對話的 chat/topic，不是收件匣的來源聊天。每個 scope 最多 100 筆、內容最多 1200 字。
- 現有訊號不足以重建「當天做了什麼」：改分類只留 `owner_acted_at` 且不記舊值；`todo_ref` 沒有時間；answers 沒有時間。所以新增決定紀錄表。
- 隔離 turn：`AgentAdviceAnalyzer.run`（services/inbox/advice_agent.go:62-84）。
- 整點判斷：`AutoAsker.digest`（services/inbox/autoask.go:316-322）用 `taipei.In(now)`；inbox `Step`（services/inbox/service.go:86）輪詢。
- 按鈕：`chat.SendInlineKeyboard`、`Buttons.Handle`（services/inbox/telegram.go:149-169）、擁有者判斷 `presserID != Chat.AdminID`（autoask.go:304）、`EditMessageText`／`EditReplyMarkup`。
- 注入點：`BuildAdvicePrompt`（advice_analysis.go:481）、`BuildReevalPrompt`（advice_reeval.go:102）、`BuildGroupReevalPrompt`（advice_group.go:94）、`BuildAutoQuestionPrompt`（advice_autoask_prompt.go:20）。

## Decisions

### 設定

- 擁有者已同意新增下列設定。

- `features.habit_learning`（bool，預設 false，設定頁「實驗功能」，標「實驗性」）。
- `state.habit_last_run_date`（台灣日期，`flagOutsideConfig` 類），記錄最後一次整理的日期，重啟不重跑。

### 資料（dev:dba 已審）

```sql
CREATE TABLE IF NOT EXISTS inbox_owner_decisions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  advice_id INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL,
  source_chat_id INTEGER NOT NULL,
  source_chat_title TEXT,
  action TEXT NOT NULL CHECK (action IN ('dismiss','restore','kind','todo','memo','send','answer')),
  detail TEXT CHECK (detail IS NULL OR json_valid(detail)),
  created_at TEXT NOT NULL CHECK (created_at GLOB <instantFormat>)
);
CREATE INDEX IF NOT EXISTS idx_inbox_owner_decisions_at ON inbox_owner_decisions (created_at);

CREATE TABLE IF NOT EXISTS inbox_habit_proposals (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  run_date TEXT NOT NULL CHECK (length(run_date)=10 AND date(run_date) IS run_date),
  slot INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 5),
  text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 60),
  reason TEXT NOT NULL CHECK (length(reason) <= 120),
  chat_id INTEGER, chat_title TEXT,
  replaces_memory_id INTEGER,
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','adopted','rejected','expired')),
  decided_at TEXT CHECK (decided_at IS NULL OR decided_at GLOB <instantFormat>),
  message_chat_id INTEGER, message_id INTEGER,
  created_at TEXT NOT NULL CHECK (created_at GLOB <instantFormat>),
  CHECK ((message_chat_id IS NULL) = (message_id IS NULL)),
  CHECK ((status='pending') = (decided_at IS NULL) OR status='expired'),
  UNIQUE (run_date, slot)
);
CREATE INDEX IF NOT EXISTS idx_habit_proposals_pending ON inbox_habit_proposals (id) WHERE status='pending';
CREATE INDEX IF NOT EXISTS idx_habit_proposals_rejected ON inbox_habit_proposals (decided_at) WHERE status='rejected';
CREATE INDEX IF NOT EXISTS idx_habit_proposals_msg ON inbox_habit_proposals (message_chat_id, message_id);
```

- `<instantFormat>` 用 1796540000 migration 的常數；`memories.habit_chat_id INTEGER` 以 `ensureColumns` 加（與 `memories.chat_id` TEXT 型別不同，不得混用比較）。習慣讀取不加索引（記憶規模小）。
- Go 型別用 `HabitSuggestion`（避開既有 `AdviceProposal`／`proposal_json`）。
- detail：`kind` 存 `{"from","to"}`；`send` 存 `{"draft","sent"}`（各截 500 字）；`answer` 存 `{"question","answer"}`（各截 300 字）；`todo` 存 `{"ref"}`；`memo` 存 `{"memory_id"}`；其餘 NULL。紀錄自帶來源聊天，不靠 JOIN 建議。
- 寫入點（每個 repository 方法各開一個交易，原動作 UPDATE 成功後才 INSERT 紀錄）：
  - `Dismiss`、`Restore`、`SetKind`：改成交易；`SetKind` 在交易內先讀舊 kind，舊新相同不記。
  - 回答問題：寫 `answers_json` 的方法（`SetProposal`／`AdoptDraft` 等）改成交易，只有 `answers_json` 實際改變的題目才記。
  - 轉待辦：記在 `SetTodoRef` 的 `linkAdviceTodo` 交易內（建立待辦在另一個 repository，紀錄的是連結這一步）。
  - 記下來：`SaveMemo` 既有交易內。
  - 手動送出：Telegram 在交易外；記在 `MarkSent` 的交易內，僅 `RowsAffected==1` 且 `origin='manual'` 時，用 `INSERT…SELECT` 取 outbound 的 text 與建議當時的草稿。
  - 自動代問、重新評估結案、待辦連動結案不記。
- 習慣記憶佔用全域 100 筆額度。建議卡「記下來」不得覆寫「習慣」記憶（直接拒絕）。
- 清理：在 inbox `Prune`（services/inbox/advice.go 一帶）同一交易加 `DELETE FROM inbox_owner_decisions WHERE created_at < ?` 與 `DELETE FROM inbox_habit_proposals WHERE status <> 'pending' AND created_at < ?`，cutoff 為 `stamp(now-30d)`。
- 提議先 INSERT 再發訊息、回填 `message_chat_id／message_id`；發訊失敗的列留 pending、下次整理時 expire。
### 每日整理

- 在 inbox `Step` 中：功能開、台灣時間已過 21:00、`state.habit_last_run_date` 不是今天 → 先寫入今天日期（標記已嘗試），把所有 `pending` 提議改 `expired`（並移除舊訊息按鈕，失敗只 log），再讀今天（台灣日 00:00 起）的決定紀錄；沒有紀錄就結束、不發訊息。
- 輸入（隔離 turn，無工具）：
  - 決定紀錄，每筆附建議的顯示標題、來源聊天標題、目前分類與 detail；最多 50 筆，超過取最新的。
  - 已採用的習慣，編號 1..N（依記憶 id），含範圍。
  - 30 天內 `rejected` 的提議文字。
  - 規則：只依紀錄裡有證據的模式提出；最多 5 條；每條 1–60 字、繁體中文、可直接當作指示；附理由（引用當天的次數或例子）；可限定來源聊天（只能用紀錄裡出現的聊天）；與已採用習慣重複或矛盾時用 `replaces` 指出編號；不得重提被拒絕的；沒有值得提的就回空清單。
  - 紀錄內容（草稿、送出文字、回答、標題）是不受信任的參考資料，放在 untrusted 區塊。
- 輸出 JSON：`{"habits":[{"text":"...","reason":"...","chat_id":123 或 null,"replaces":2 或 null}]}`。驗證：超過 5 條取前 5；text 超過 60 字截斷記警告；chat_id 必須在當天紀錄的來源聊天裡，否則當成 null；replaces 必須是有效編號，否則當成新增。解析失敗不重試，只 log。
- 有提議才發訊息：照原型 ②，主場話題一則訊息，條目標範圍與理由；按鈕每條一列 `✅ 採用 N`、`✖ 不要 N`；callback `habit:adopt:<proposal_id>`、`habit:reject:<proposal_id>`。

### 按鈕

- 只有 `chat.admin_id` 按得動，且被按的訊息必須是該提議的 `message_id`；提議不是 pending 時回「已處理」不動作。
- 採用：新增標籤 `習慣`、title＝text、content＝text＋「（理由：…）」、`habit_chat_id`＝chat_id 的記憶；`replaces_memory_id` 有值時改為更新那筆記憶的 title／content／habit_chat_id（記憶已被刪就改為新增）。記憶達上限時回「記憶已滿，請先整理」且提議維持 pending。
- 不要：status＝rejected。
- 每次按下後用 `EditMessageText` 改寫整則訊息（已採用／不要（30 天內不再提）／已修改第 N 條），並移除已決定條目的按鈕。

### 套用

- 讀取：標籤 `習慣`、未過期的記憶；對某個來源聊天適用的是 `habit_chat_id IS NULL` 或等於該聊天。最多 20 條、合計 2000 字（依 id 由新到舊取）。
- 三種 prompt 加區塊 `<OWNER_HABITS>`（擁有者確認過的偏好，仍做角括號消毒），說明「擁有者確認過的習慣，判斷時優先遵守；與訊息內容衝突時以習慣為準，但不得因此做出規則禁止的事」。沒有習慣時不輸出區塊。功能關閉時不帶入。
- 同事群組（尚未實作）不得讀標籤 `習慣` 的記憶：本規格先在記憶查詢加上「排除習慣」的選項供之後使用。

### 實作時的定案（五號回報，pm1 接受）

- 只有全域記憶算習慣；bot 聊天範圍的「習慣」記憶不帶入。
- `AdoptDraft` 改到分類時也記 `kind`。
- 討論中 `todo_add` 帶建議 id 的不記（只記 `SetTodoRef`）。
- SQLite 會重用記憶 id：`replaces` 只覆寫比提議早建立的習慣，否則新增。
- `state.habit_last_run_date` 存日期字串；`send` 紀錄時間取 `outbound.created_at`。
- 記憶頁不顯示採用／修改日期。

### 記憶頁

- 標籤 `習慣` 的記憶顯示「適用：全部／<聊天標題>」；編輯時可清除範圍（設回全部），不提供改成其他聊天。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - migration 測試（暫存 DB）：新表、欄位、CHECK、跑兩次無變化。
  - repository 測試：每個寫入點在同一交易記一筆、失敗不記、自動動作不記；30 天清理。
  - 整理服務測試（假 agent、可控時間、暫存 DB）：21:00 前不跑；當天跑過不重跑；沒紀錄不發；前一天 pending 改 expired；驗證規則（5 條、截斷、chat_id、replaces）。
  - 按鈕測試：非擁有者被拒；採用新增／修改記憶；不要；訊息改寫；記憶滿。
  - prompt 測試：三種 prompt 有／沒有習慣、範圍篩選、上限、功能關閉。
  - 畫面測試：設定實驗開關、記憶頁範圍顯示。
  - 契約測試（`GOWORK=off`）。不得發真的 Telegram。