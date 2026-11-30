## Why

五號做 `untrusted-read-excludes-secrets` 時，發現不可信回合（prompt 含別人寫的收件匣內容）還有三個缺口：

1. **綁了專案的對話，討論回合走一般的 ProjectGate**：指令（execute）、fetch 一律放行，唯讀專案也一樣；可寫專案連寫入都放行。受注入的回合可以用指令讀 `telebrain.db`，再用 fetch 把內容送出去。這違反「討論回合只能唯讀」的原意（`inbox-advice-thread` 的 read-only project access）。
2. **閘門只看得到 agent 主動徵詢的操作**：`ClaudeCodeProfile` 帶著 `--allowedTools mcp__*` 和 `--permission-mode acceptEdits`。如果 Claude Code 讀工作目錄內的檔案、呼叫 MCP 工具時不會徵詢，這些操作就完全繞過閘門，`untrusted-read-excludes-secrets` 也擋不到。目前只是讀程式的推論，還沒實測。
3. **`send_file` 的「必須在專案內」檢查只用 `EvalSymlinks`**：專案內的 junction 可能讓它送出專案外的檔案。目前同樣是推論，還沒有測試。

## What Changes

- 討論回合不分有沒有綁專案，一律使用同一套唯讀閘門：拒絕指令、fetch、寫入；讀取只放行已註冊專案內、而且不是機密檔的檔案。
- 驗證 Claude Code 在目前啟動參數下，哪些操作會徵詢、哪些不會：讀工作目錄內外的檔案、搜尋、MCP 工具、內建網路工具。依結果修正：例如不可信回合期間，`mcp__*` 也要經過閘門，或者 Claude Code 的工作目錄不可以含有機密檔。
- `send_file` 的專案範圍檢查要能處理 junction 和 reparse point（例如用 `GetFinalPathNameByHandle` 取最終路徑），並補測試。

## Impact

- 影響規格：`go-inbox-advice`、`go-mcp-tools`。
- 影響程式：`services/brain/advice.go`、`services/brain` 的閘門選擇、`services/agent/acp`（Claude 啟動參數或閘門）、`services/mcp/general_tools.go`、測試與契約測試。
