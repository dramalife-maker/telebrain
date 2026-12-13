## 1. 實作

- [x] 1.1 移除外部待辦工具對收件匣來源（`inbox_advice`、`inbox_candidate`、連到建議）的過濾，外部 client 的 `mytodo_list`、`mytodo_completed`、`mytodo_get` 與主 MCP 回同樣的待辦與內文（外部待辦的 `[外部:名稱]` 前綴規則不受影響）。驗證：把原本的 `Test_External_AnswersAnInboxTodoAsNotFound` 改成「外部 client 讀得到 inbox_advice、inbox_candidate、連到建議的待辦，內文完整」；外部工具其他測試仍通過。
- [x] 1.2 設定頁連接 AI 第 2 步「待辦清單」說明改為「只能看，不能改或刪；從收件匣轉來的待辦，內文也會一起給。」；`CHANGELOG.md` Changed 一句白話（外部 AI 現在也看得到從收件匣轉來的待辦）。驗證：前端測試若斷言該文字則同步更新，工人 content review。
- [x] 1.4 外部記憶工具不再依 client 標籤過濾，回所有未過期全域記憶（不含習慣與綁聊天的）；API 不再收／回 tags、`available_tags`；設定頁第 2 步拿掉標籤 chips，AI 卡片寫「看得到你的記憶」；`mcp_client_memory_tags` 表保留不用、不寫 migration；CHANGELOG Changed 一句白話。驗證：情境「Memory scope of a client」「Choices map to tools」；原「No tags reads nothing」測試改為不帶標籤也讀得到全部；前端測試同步。
- [x] 1.3 [after: 1.1, 1.2, 1.4] `make build`、`make test`、`make linter`、契約測試（`GOWORK=off`）全綠。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.3] 擁有者請 Claude 列出未完成待辦，數量與控制台一致；請它列出記憶，看得到各種標籤的全域記憶。驗證：擁有者確認。
