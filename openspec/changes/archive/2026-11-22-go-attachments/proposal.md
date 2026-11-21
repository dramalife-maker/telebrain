## Why

`contract-tests-batch7` 對 Go 版的 `Test_Document_UploadStoresAndNotifies` 失敗：Go 版收到 Telegram 文件時不會下載，也不會通知 agent。使用者會在聊天中傳檔案給大腦看，Go 版取代 Rust 版前必須補齊。

## What Changes

- 接受通過聊天／發送者／thread 白名單的 `document` 訊息，以 Bot API `getFile` 下載，不解析內容；其他非文字媒體照舊丟棄。
- 存放在目前 session 工作目錄下的 `.brain/temp`（綁專案時為專案路徑），檔名以原訊息 id 為前綴，規則比照 Rust 版。
- agent prompt 前加一行附件通知（相對於工作目錄的路徑）；下載失敗時改加失敗通知。文字比照 Rust 版。
- 每次成功下載寫入 `doc_downloads` 紀錄。
- 背景清理：依保留期限（預設 168 小時，可由設定調整）刪除過期檔案並標記 `deleted`；檔案已不存在視為成功；接上共用關閉流程。

## Non-Goals

- 檔案過大時改用 MTProto 使用者帳號下載（`mtproto-document-fallback`，留給收件匣那一批）。
- `doc_downloads` 表的重建（已由 `go-schedules` 處理）。

## Capabilities

### New Capabilities

- `go-attachments`：Go 版文件附件下載、通知與清理需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-attachments（新）
- Affected code（go-rewrite 分支）:
  - New: 附件下載與清理服務、doc_downloads repository 與測試
  - Modified: services/telegram/、services/brain/（prompt 前置通知）、cmd/server/（背景任務生命週期）、cmd/server/wire.go
  - Removed: none
