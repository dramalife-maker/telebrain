## Context

- 建議由 `Brain::try_deliver_inbox_advice`（`src/brain.rs`）在主場（`group_id`＋`home_thread_id`）的日常 session 送出，`inbox_advice_batches.sent_message_id` 記錄 Telegram 訊息 id。
- 使用者訊息經 `TelegramAdapter` 的 `inbox_tx`（`src/chat/telegram.rs`）進入主迴圈，由 `Brain::handle` 處理；`resolve_advice_note` 在訊息「回覆了建議訊息」時，以 `find_advice_by_delivery` 找到建議並把建議內容加進 prompt。
- `Brain::run_prompt` 先以 `chat.send(chat_id, 佔位文字, thread_id, None, …)` 送出佔位訊息，完成後編輯成回答（rich message 時刪除佔位並另送）。
- 大腦日常 session 掛載 telebrain MCP（`src/mcp/tools.rs`）。

## Goals / Non-Goals

**Goals:**

- 建議討論可被完整記錄與讀取，網頁與 Telegram 是同一串。
- 大腦能以結構化方式提議新草稿與標記已回答問題。

**Non-Goals:**

- 面板 UI、補記舊討論、建議專屬 session、Telegram 採用按鈕、編輯討論訊息。

## Decisions

### 討論記錄表

`inbox_advice_messages`：`id`、`advice_id`（FK `inbox_advice_batches.id`，ON DELETE CASCADE）、`role`（`user`／`brain`）、`text`、`via`（`telegram`／`console`）、`chat_id`、`thread_id`、`telegram_message_id`（可 NULL，例如送出失敗）、`created_at`；索引 `(chat_id, thread_id, telegram_message_id)` 與 `(advice_id, id)`。

### 回覆鏈判定

新增 `resolve_advice_for_reply(pool, chat_id, thread_id, reply_to_id) -> Option<advice_id>`：先以 `find_advice_by_delivery` 比對建議訊息，再比對 `inbox_advice_messages.telegram_message_id`。`resolve_advice_note` 改用它；找到時把這則使用者訊息記為 `role=user`（`via` 依來源，見下）並在 prompt 加建議內容、已回答問題與待處理提議。

### 大腦回答接上回覆鏈

`handle` 取得 advice_id 時，`run_prompt` 以 `reply_to = 觸發訊息 id` 送出佔位訊息；回答完成後把最終文字與最終 Telegram 訊息 id（編輯則為佔位 id，rich message 另送則為新 id）記為 `role=brain`。出錯時記錄錯誤文字。非討論訊息的行為不變。

### 網頁送出

`POST /api/inbox/advice/{id}/messages` `{ text }`（去頭尾空白後 1–4000 字）：

1. 驗證建議存在且 `status='sent'`；否則 404／400。
2. 取該建議討論最後一則有 `telegram_message_id` 的訊息，沒有則用建議的 `sent_message_id`，作為回覆目標。
3. bot 在主場話題送出 `（控制台）<text>` 並回覆該目標；失敗回 502，不記錄、不交給大腦。
4. 以送出的訊息 id 記錄 `role=user, via=console`，並把一則合成的 `IncomingMessage`（admin 發送者、主場、`reply_to_message_id` 為該 bot 訊息 id、文字為原 text）推入 `inbox_tx`，走與 Telegram 訊息相同的排隊與處理流程。
5. 回 202 `{ ok: true, message_id }`。

合成訊息的 `resolve_advice_note` 會因回覆目標在討論中而找到同一建議；此時不得重複記錄使用者訊息（以 telegram_message_id 已存在判定）。

### 提議與已回答

`inbox_advice_batches` 以 `ensure_column` 新增 `proposal_json TEXT`（`{"reply_draft": "...", "created_at": "..."}`）與 `answers_json TEXT`（`{"<question index>": "<answer>"}`）。

- MCP `inbox_advice_propose { advice_id, reply_draft?: string, answers?: [{ index, answer }] }`：建議須為 `sent`；`index` 從 0 起且小於問題數；有 `reply_draft` 時覆寫 `proposal_json`；`answers` 合併進 `answers_json`。兩者皆缺回錯誤。
- MCP `inbox_advice_adopt_draft { advice_id }`：把 `proposal_json.reply_draft` 寫入 `result_json.reply_draft` 並清除 `proposal_json`；沒有提議回錯誤。
- `POST /api/inbox/advice/{id}/proposal/adopt` 同 adopt；`/discard` 清除 `proposal_json`。沒有提議回 400。

### 讀取接口

`GET /api/inbox/advice/{id}/thread` → `{ ok, messages: [{ id, role, text, via, created_at }], proposal: { reply_draft, created_at } | null, answers: { "<index>": "<answer>" }, reply_draft, busy }`；`messages` 依 `id` 舊到新；`busy` 為主場 session 是否正在處理；時間 UTC。

## Implementation Contract

**Behavior**

- Telegram 回覆建議（或回覆討論中的訊息）→ 記錄使用者訊息，大腦回答以回覆送出並記錄。
- 網頁送出 → Telegram 主場出現 `（控制台）…` 回覆討論最後一則 → 大腦依序處理並回答 → 兩則都可由 thread 接口讀到。
- 大腦呼叫 propose → thread 接口出現 proposal 與 answers；adopt 後 `reply_draft` 更新、proposal 清空；`GET /api/inbox` 的 advice `reply_draft` 同步。

**Interface**：見 Decisions；設定 API 沿用 same-origin 保護；`SettingsState` 注入發送與排隊所需的 handle（設定模式為 `None`，接口回 503）。

**Failure modes**：bot 送出失敗 → 502 不交給大腦；建議非 `sent` → 400；記錄寫入失敗只記 log，不影響 Telegram 回答。

**Acceptance criteria**

- `cargo test`：回覆鏈判定（建議訊息、討論訊息、無關訊息）、使用者與大腦訊息記錄（含不重複）、大腦回答帶 reply_to、網頁送出流程（以假 chat 與假 inbox 通道：送出內容、回覆目標選擇、合成訊息、502 不交給大腦）、MCP 兩工具的驗證與狀態、adopt／discard 接口、thread 接口形狀與排序、遷移冪等。
- 既有 brain、telegram、MCP 測試期望值不變。

**Scope boundaries**

- In：資料表與欄位、回覆鏈、大腦回答 reply_to、MCP 工具、四支 API、文件。
- Out：控制台面板、舊討論、Telegram 按鈕。

## Risks / Trade-offs

- [主場話題出現 bot 代貼訊息] → 以 `（控制台）` 前綴標明來源，為使用者選定的取捨。
- [rich message 回答另送新訊息] → 記錄最終送出的訊息 id，回覆鏈以它延續。
- [遷移正式資料庫] → 只新增表與欄位；上線前備份。
