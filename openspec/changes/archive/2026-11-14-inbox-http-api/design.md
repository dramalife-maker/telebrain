## Context

- 摘要（`src/inbox/pipeline.rs` 的 `run_digest_pipeline`）挑出候選後組成 `ConfirmList`，由注入的 `send_confirm`（`src/inbox/runtime.rs` → `src/chat/telegram.rs`）送到主場，每筆附 `inbox:add|dismiss:<chat_id>:<thread_key>:<message_id>` 按鈕。候選本身不持久化。
- 處理狀態寫在原始收訊紀錄 JSONL 的 `status`（`captured`／`dismissed`，`src/inbox/confirm.rs` 的 `mark_status`）；`confirm_add` 先呼叫 sink（`MytodoSink` 或 `McpAgentSink`）取得 `ref` 再標記，並以 inflight 鎖避免重複。
- Telegram callback 的完整處理（選 sink、呼叫 `confirm_add`／`confirm_dismiss`、轉成 `InboxActionResult`）寫在 `src/main.rs` 的 `set_inbox_handler` closure。
- 建議存在 `inbox_advice_batches`（`result_json` 為 `AdviceAnalysisResult`：`summary`、`facts`、`questions`、`next_step`、`reply_draft`）；`status='sent'` 表示已送達，`ignored` 為分析後不需建議，`expired` 為 24 小時內未送達。
- 上次摘要結束時間存在 `<data_dir>/.brain/inbox/last_digest_end.utc`（`load_last_digest_end`）；摘要時刻在設定 `inbox.digest_times`。

## Goals / Non-Goals

**Goals:**

- 候選與建議的處理狀態有單一資料來源，Telegram 與網頁一致。
- 提供 `console-inbox` 需要的讀取與操作接口。

**Non-Goals:**

- 網頁畫面、討論面板、摘要與建議流程本身的改動。

## Decisions

### 候選寫入時機與內容

`send_confirm` 成功送出後，對 `ConfirmList.entries` 逐筆 upsert `inbox_candidates`（唯一鍵 `chat_id, thread_key, message_id`；已存在則不覆蓋狀態）。欄位：`id`、`chat_id`、`thread_key`（無話題為空字串）、`message_id`、`label`（`candidate_label` 輸出）、`chat_title`、`thread_title`、`message_date`、`text`（訊息文字，截 500 字）、`status`（`pending`／`captured`／`dismissed`）、`todo_ref`、`created_at`、`updated_at`。送出失敗不寫入。

### 共用處理動作

`InboxActions`（`src/inbox/actions.rs`）持有 inbox root、pool、待辦目的地設定與 agent 名稱，提供：

- `add(chat_id, thread_key, message_id) -> InboxActionResult`：沿用 `main.rs` 現有邏輯（選 sink、`confirm_add`、inflight），成功時把對應 `inbox_candidates` 設為 `captured` 並記 `todo_ref`。
- `dismiss(...)`：`confirm_dismiss` 後設為 `dismissed`。
- `restore(...)`：只允許 `dismissed` → `pending`，清除 JSONL `status`（`confirm.rs` 新增 `clear_status`），其他狀態回 `AlreadyProcessed`。

Telegram closure 改為呼叫 `InboxActions`，回覆文字與 `InboxActionResult` 對應不變。沒有 `inbox_candidates` 列的舊確認訊息按鈕照常運作（只更新 JSONL）。

### 建議欄位

`inbox_advice_batches` 以 `ensure_column` 新增 `sent_at TEXT` 與 `dismissed_at TEXT`；遷移時 `UPDATE ... SET sent_at = updated_at WHERE status='sent' AND sent_at IS NULL`。`record_delivery_success` 同時寫 `sent_at`。略過設 `dismissed_at = datetime('now')`，復原設回 NULL；只對 `status='sent'` 的列有效。

### 讀取與過期

`GET /api/inbox` 回傳：

```json
{
  "ok": true,
  "last_digest_at": "2026-11-13 13:00:00 | null",
  "next_digest_at": "2026-11-14 13:00:00 | null",
  "pending_count": 3,
  "candidates": [{ "id": 1, "chat_id": -100, "thread_id": "42|null", "message_id": 9001, "label": "…", "chat_title": "…", "thread_title": "…|null", "message_date": "…", "text": "…", "created_at": "…", "expired": false }],
  "advice": [{ "id": 20, "chat_title": "…", "thread_title": "…|null", "summary": "…", "facts": ["…"], "next_step": "…", "questions": ["…"], "reply_draft": "…|null", "sent_at": "…", "expired": false }]
}
```

時間一律 UTC `YYYY-MM-DD HH:MM:SS`。`candidates` 只含 `pending`；`advice` 只含 `status='sent'` 且 `dismissed_at IS NULL`；兩者依時間新到舊。`expired` 為候選 `created_at` 或建議 `sent_at` 早於現在 7 天。`pending_count` 為未過期候選數加未過期建議數。`next_digest_at` 依 `inbox.digest_times` 與 `scheduler.timezone` 算出下一個時刻；未設定時為 null。

### 操作接口

- `POST /api/inbox/candidates/{id}/accept` → 200 `{ ok, ref }`；409 處理中；404 不存在；400 狀態不是 `pending`（`這則已處理過`）；502 sink 失敗（`error`）；504 超過 120 秒。
- `POST /api/inbox/candidates/{id}/dismiss` → 200；400 非 `pending`；404。
- `POST /api/inbox/candidates/{id}/restore` → 200；400 非 `dismissed`；404。
- `POST /api/inbox/advice/{id}/dismiss`、`/restore` → 200；400 狀態不符；404。
- `SettingsState` 新增 `inbox_actions: Option<Arc<InboxActions>>`；設定模式或收件匣未啟用時，`GET` 回 `{ ok: true, enabled: false }`，操作接口回 503。

## Implementation Contract

**Behavior**

- 摘要送出確認清單後，`GET /api/inbox` 列出這些候選；在 Telegram 或網頁加入／略過後，候選從列表消失，另一邊再操作回「這則已處理過」。
- 略過後復原，候選回到列表，Telegram 按鈕可再操作。
- 已送達的建議出現在列表；略過後消失，復原後回來。
- 滿 7 天的項目 `expired: true`，不計入 `pending_count`，操作照常。

**Interface**：見 Decisions 的 JSON 與狀態碼；三組接口沿用設定 API 的 same-origin 保護。

**Failure modes**：sink 失敗回 502 並保留 `pending`；逾時回 504，背景中的 sink 呼叫不中止（inflight 鎖仍防重複）；寫入 `inbox_candidates` 失敗只記 log，不影響 Telegram 確認訊息。

**Acceptance criteria**

- `cargo test`：`inbox_candidates` 寫入（重複 digest 不覆蓋狀態、送出失敗不寫入）、`InboxActions` 三動作與狀態同步（含無候選列的舊按鈕）、`clear_status`、建議 `sent_at` 回填與寫入、`GET /api/inbox` 過期與排序與 `pending_count`、各操作接口狀態碼（以假 sink 測 502、以極短逾時測 504）。
- 既有 Telegram callback 測試（`src/chat/telegram.rs`）與 inbox 測試不改期望值且通過。

**Scope boundaries**

- In：資料表與欄位、`InboxActions`、main.rs callback 改接、設定 API、文件。
- Out：網頁、討論面板、摘要／建議演算法、Telegram 訊息編輯。

## Risks / Trade-offs

- [遷移正式資料庫] → 只新增表與欄位，`ensure_column` 冪等；上線前備份 `telebrain.db`、`-wal`、`-shm`。
- [JSONL 與資料表兩處狀態] → 只經 `InboxActions` 修改，JSONL 仍是摘要排除已處理訊息的依據。
- [加入待辦逾時後背景仍可能成功] → 列表下次讀取時反映 `captured`；前端顯示逾時訊息提示稍後重新整理。
