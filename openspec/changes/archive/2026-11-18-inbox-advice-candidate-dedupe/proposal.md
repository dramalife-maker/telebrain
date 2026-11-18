## Why

同一則來源訊息常同時出現在收件匣候選（每日 12:30／20:00 摘要）與主動建議（每 10 分鐘），operator 收到兩次 Telegram 通知、控制台收件匣也列兩筆。2026-11-18 本機 `telebrain.db` 實測：候選 #9 與建議 #69、候選 #6 與建議 #61、候選 #8 與建議 #63 指向同一則訊息。

## What Changes

- 摘要選候選時，略過已被 ready 或 sent 狀態主動建議擁有的來源訊息（含之後被 dismissed／resolved 的建議）；這類訊息不呼叫分類模型、不進 Telegram 確認清單。被建議判為不用回（ignored）、failed、expired 的訊息照常可成為候選。
- `GET /api/inbox` 不列出、也不計入來源訊息已被 ready／sent 建議擁有的 pending 候選，涵蓋改動前已存在的重複。
- 新增 `POST /api/inbox/advice/{id}/accept`：以該建議擁有的最新一則 inbound 來源訊息，走既有「加入待辦」流程與待辦目的地；建議本身保持原狀，並記錄待辦 ref。
- 控制台建議詳情新增 `加入待辦` 按鈕；已加入時顯示 `已加入待辦` 與 ref。
- `inbox_advice_batches` 新增可為空欄位 `todo_ref`。

## Non-Goals

- Telegram 主場建議通知上的「加入待辦」按鈕。
- 以建議摘要（而非來源訊息）產生待辦標題。
- 主動建議同話題／跨話題去重（由 `advice-dedupe-open-matters` 處理）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-digest`：候選選取排除已被主動建議擁有的來源訊息。
- `inbox-http-api`：收件匣列表隱藏重複候選；新增建議加入待辦 API；建議項目帶 `todo_ref`。
- `inbox-console`：建議詳情加入待辦按鈕與已加入狀態。

## Impact

- Affected specs: inbox-digest, inbox-http-api, inbox-console
- Affected code:
  - Modified: src/inbox/candidates.rs, src/inbox/pipeline.rs, src/inbox/runtime.rs, src/inbox/advice_store.rs, src/inbox/actions.rs, src/db/store.rs, src/db/schema.sql, src/settings/handlers.rs, src/settings/tests.rs, src/static/js/inbox/detail.js, scripts/test-control-panel.cjs
  - New: none
  - Removed: none
- 排程：與 `advice-dedupe-open-matters` 同改 `src/inbox/advice_store.rs`，須在其完成後實作。
