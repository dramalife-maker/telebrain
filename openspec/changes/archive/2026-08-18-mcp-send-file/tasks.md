## 1. Relay 與 MCP send_file

- [x] 1.1 寫失敗測試：`send_file` 把檔 append 進同 key；隨後 `send_message` 蓋寫 text 但 files 仍在；pop JSON 含 `files`（Requirement「send_message relays through the owning process rather than calling Telegram directly」；Decision「send_file 走同一條 relay」）。驗證：`cargo test` 該測試失敗。
- [x] 1.2 寫失敗測試：路徑不在 enabled 專案、缺檔、目錄、超過 50MiB 回錯誤且不進 relay；專案內檔成功（Requirement「send_file accepts only files inside registered projects」；Decision「路徑必須在已註冊專案內」）。驗證：測試失敗。
- [x] 1.3 實作 `RelayedReply.files`、`send_file` 工具、`TOOL_NAMES`／`permission_titles`；`send_file` 不查 allowlist（Requirement「send_message does not re-validate the chat allowlist」「Outbound paths do not re-check the chat allowlist」）。驗證：1.1、1.2 通過；allowlist 斷言仍成立。

## 2. ChatAdapter 與回合送出

- [x] 2.1 寫失敗測試：Telegram adapter `send_file` 會走 document 路徑（可用 mock／錄製參數）；大腦只有 files 時不使用空回覆 fallback 字串（Requirement「send_message is the only path for an agent reply to reach Telegram」「A finished turn without a send_message call still produces a reply」；Decision「ChatAdapter 新增 send_file」「回合結束後的送出順序」）。驗證：測試失敗。
- [x] 2.2 `ChatAdapter::send_file` + Telegram `sendDocument`；`take_reply`／送出先 edit 文字（或「已傳送檔案」）再依序送檔。驗證：2.1 通過。

## 3. 排程與摘要

- [x] 3.1 寫失敗測試：排程 agent 只 relay files、text 空，視為成功並送檔，不是 `沒有呼叫 send_message`（Decision「回合結束後的送出順序」）。驗證：scheduler 測試失敗。
- [x] 3.2 排程 briefing 允許 `send_file`；摘要回合既有 pop 仍丟掉含檔 relay（Requirement「Summary failures do not block close or clear prior summary」；Decision「摘要回合丟棄含檔的 relay」）。驗證：3.1 通過；摘要丟棄測試（含 file entry）通過。
