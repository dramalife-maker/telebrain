## Context

收件匣有兩條獨立管線讀同一批 Inbox JSONL 紀錄：

- **摘要候選**（`run_digest_pipeline` → `select_candidates`）：每日 12:30／20:00，對未回覆 inbound 呼叫分類模型判斷是否為請求／任務，送 Telegram「Inbox 待確認」清單並寫入 `inbox_candidates`；候選可「加入待辦」（`InboxActions::add`）。
- **主動建議**：每 10 分鐘，把來源訊息寫入 `inbox_advice_inputs`（所有權），分析後送主場通知。

兩者互不知情，因此同一則訊息會有一筆候選與一筆建議。主動建議幾乎總是先到（10 分鐘 vs 一天兩次）。

## Goals / Non-Goals

**Goals:**

- 已由主動建議呈現的訊息，不再成為摘要候選，也不在控制台收件匣重複列出。
- 從建議也能把訊息加入待辦，與候選走同一條待辦流程。

**Non-Goals:**

- Telegram 建議通知上的加入待辦按鈕。
- 以建議摘要產生待辦內容。
- 主動建議自身的去重（`advice-dedupe-open-matters`）。

## Decisions

### 「已呈現」的定義：ready 或 sent 建議擁有的來源

來源訊息 `(chat_id, thread_key, message_id)` 出現在 `inbox_advice_inputs`，且所屬批次 `status` 為 `ready` 或 `sent`（不論 dismissed_at／resolved_at）時視為已呈現。dismissed 代表 operator 已處理過該建議；resolved 代表事情已結束，兩者都不該再以候選出現。`ignored`（模型判為不用回）、`failed`、`expired`、`pending_analysis` 不算，訊息仍可成為候選，確保「不用回但該記待辦」的提醒類訊息不漏。

替代方案「只要被建議擁有就排除」會讓 ignored 的提醒類訊息永遠進不了待辦，捨棄。

### 摘要端過濾：呼叫端預載集合

`run_digest_pipeline` 為同步函式且無資料庫連線。呼叫端（`src/inbox/runtime.rs` 的 digest tick 與強制摘要）在呼叫前從 SQLite 載入已呈現來源集合，經 `DigestPipelineDeps` 新增欄位傳入；`select_candidates` 在 captured／dismissed 判斷之後、呼叫分類模型之前略過集合內的 inbound，省下模型呼叫。

### 列表端過濾：涵蓋歷史重複

`GET /api/inbox` 的 pending 候選排除來源已呈現者，`pending_count` 同步不計。資料列不改狀態，保留可追查性。改動前已存在的重複（例如候選 #9／建議 #69）因此自動從列表消失。

### 建議加入待辦：沿用候選流程

`POST /api/inbox/advice/{id}/accept` 取該建議在 `inbox_advice_inputs` 中 `source_message_id` 最大的 inbound 來源，呼叫既有 `InboxActions::add(chat_id, thread_id, message_id)`，因此待辦目的地（mytodo／MCP agent）、內容模板、JSONL captured 標記、處理中鎖都與候選一致。成功後把回傳 ref 寫入建議的 `todo_ref`；建議不 dismiss、不改狀態（可能仍需回覆）。

替代方案「以建議 summary／next_step 當待辦內容」需要新的待辦內容模板與 MCP agent 指令，本次捨棄。

### `todo_ref` 欄位

`inbox_advice_batches` 新增可為空 `todo_ref TEXT`，以既有 `ensure_column` 模式於啟動時補上，並同步 `src/db/schema.sql`。列表 API 的建議項目帶 `todo_ref`（未加入為 null）。

## Implementation Contract

**In scope：**

1. 已呈現來源查詢（`src/inbox/advice_store.rs`）：回傳 ready／sent 批次擁有的來源 key 集合。
2. 摘要候選排除已呈現來源，且不對其呼叫分類模型。
3. `GET /api/inbox`：pending 候選排除已呈現來源；建議項目帶 `todo_ref`。
4. `POST /api/inbox/advice/{id}/accept`：成功回 `{ ok: true, ref }` 並持久化 `todo_ref`；同一來源加入中回 409；待辦目的地失敗回 502（`todo_ref` 不寫）；120 秒逾時回 504；未知 id 回 404；建議非 sent、已 dismissed／resolved、已有 `todo_ref`、或沒有可用 inbound 來源回 400；收件匣未啟用回 503。
5. 控制台建議詳情：`todo_ref` 為 null 時顯示 `加入待辦`，互動規則比照候選（`加入中…`、提示文字、502／504 紅框、400 重新載入），成功後顯示 `已加入待辦 <ref>` 且建議保留在列表；`todo_ref` 非 null 時直接顯示 `已加入待辦 <ref>`、無按鈕。

**驗收：** `cargo test --lib`（candidates、advice_store、settings 測試）與 `node scripts/test-control-panel.cjs` 新增案例通過，見 tasks。

**Out of scope：** Telegram 通知按鈕、待辦內容模板、候選資料列狀態改寫、主動建議去重邏輯。

## Risks / Trade-offs

- [摘要跑在建議分析之前（建議仍 pending_analysis），同一訊息仍可能兩邊都出現] → 列表端過濾在建議送出後隱藏該候選；Telegram 確認清單已送出的部分不追回。
- [operator dismiss 建議後，該訊息不再有候選，若其實需要記待辦就得在 dismiss 前從建議加入] → 建議詳情提供 `加入待辦`；dismissed 建議可 restore 後再加入。
- [加入待辦用的是最新 inbound 來源，不一定是最關鍵那則] → 待辦內容模板含來源 chat／thread／message，operator 可在待辦中編輯。

## Migration Plan

啟動時 `ensure_column` 補 `todo_ref`，無資料回填。上線前備份 `telebrain.db`、`-wal`、`-shm`。回滾：還原程式；多出的欄位舊程式忽略。須在 `advice-dedupe-open-matters` 實作完成後再開始（同改 `src/inbox/advice_store.rs`）。

## Open Questions

無。
