## 1. 確認

- [x] 1.1 讀本機 claude-agent-acp 原始碼，確認 `_meta.claudeCode.options` 的 `tools`、`disallowedTools`、`settingSources` 會傳給 SDK；實測帶圖片的分析讀圖需不需要 Read 工具（design「分析 session 的 `_meta`」）。結論寫在本任務下方。不支援時停下回報 pm1。

  結論（2026-12-05，claude-agent-acp 0.112.0／claude-agent-sdk 0.3.331）：
  - 讀碼：`dist/v1/acp-agent.js` 以 `...userProvidedOptions` 覆蓋預設 `settingSources`，`tools` 取 `userProvidedOptions.tools`，`disallowedTools` 合併，`settings` 經 `configuredSettings` 保留。三個選項都會傳到 SDK。
  - 實測（暫存資料夾、model haiku、讀 `_claude/sdkMessage` 的 init）：現行 `_meta` 看得到全部內建工具（含 Bash、PowerShell、Write）與使用者全域 MCP 的 58 個工具；`tools=[]`＋`disallowedTools=["*"]`＋`settingSources=[]` 時內建工具與 MCP 都是 0、沒有 tool_call。
  - 讀圖需要 Read（ACP 後端只送文字區塊，圖片以路徑給）：`tools=[]` 讀不到；`tools=["Read"]`＋`disallowedTools=["*"]` 連 Read 一起拿掉；`tools=["Read"]`＋列名 disallow 時只剩 Read、MCP 0，讀圖先徵詢再回答正確。走 design 的分流。

## 2. 實作

- [x] 2.1 [after: 1.1] ClaudeCode `IsolatedAnalysis` session 的 `_meta` 合併三個欄位（保留 `ask=["*"]`），帶圖片的分析依 1.1 結論處理。驗證：acp 單元測試涵蓋分析 session payload、非分析 session 不帶、帶圖片分析的 payload。

## 3. 驗證

- [x] 3.1 [after: 2.1] 實機冒煙（暫存 DB，30 分鐘時限）：真實 adapter 跑一次要求讀檔的分析（無 tool_call、結果正常）與一次帶圖片的分析（讀得到圖）；`make build`、`make test`、`make linter` 通過，契約測試全綠；`CHANGELOG.md` 一句白話。（pm2 驗收 2026-12-05）

  冒煙（2026-12-05，真實 adapter、`AgentAdviceAnalyzer` 實際路徑、model haiku、暫存資料夾、不用資料庫與 Telegram；側錄 ACP 往返）：
  - 送出的 `session/new` 帶三欄與 `ask=["*"]`、`mcpServers=[]`，`set_mode` 為 `default`；帶圖片的是 `tools=["Read"]`＋列名 disallow。
  - 訊息要求讀本機檔案：線路上沒有任何 tool_call、沒有徵詢、檔案內容沒有出現，結果可解析並建議不要照做。
  - 帶一張紅色色票：一次 Read（徵詢後放行），結果可解析並正確回答紅色。
  - `make build`、`make test`（113 ok）、`make linter`（0 issues）通過，契約測試全綠。
