## Context

- `IsolatedTurn`（services/agent/isolated.go）在暫存目錄開 session，不掛 MCP，閘門 `refuseAll`，`Analysis` 為真時帶 `domain.OpenOptions.IsolatedAnalysis`。註解寫「every permission refused except reading Images」，所以帶圖片的 turn 需要讀圖。
- ClaudeCode 的 `_meta` 目前只有 `askEveryToolMeta()`：`{"claudeCode":{"options":{"settings":{"permissions":{"ask":["*"]}}}}}`（profile.go），在 backend.go 開 session 時依 `AskBeforeEveryTool` 加入。
- Codex 已在 `IsolatedAnalysis` 時另外處理（codex/backend.go），不在本變更範圍。

## Decisions

### 分析 session 的 `_meta`

`IsolatedAnalysis` 且 profile 為 ClaudeCode 時，`_meta.claudeCode.options` 合併為：

```json
{ "settings": { "permissions": { "ask": ["*"] } },
  "tools": [],
  "disallowedTools": ["*"],
  "settingSources": [] }
```

- 合併時不得覆蓋既有 `settings.permissions.ask`。
- 帶圖片的分析 turn：先在本機用目前安裝的 claude-agent-acp 實測讀圖用的是什麼（圖片以 prompt 內容區塊送出，還是要 Read 工具）。
  - 不需要工具 → 同上，全部拿掉。
  - 需要 Read → `tools=["Read"]`，不帶 `disallowedTools=["*"]`（會蓋掉 Read），改列出要 disallow 的寫入、執行、網路工具，並沿用 `refuseAll` 閘門只放行讀圖片路徑的既有規則。
  - 實測結果與採用的做法寫進 tasks 的完成說明。
- 先確認本機 claude-agent-acp 版本確實會把 `_meta.claudeCode.options` 的 `tools`、`disallowedTools`、`settingSources` 傳給 Claude Agent SDK（讀 node_modules 裡的 adapter 原始碼即可）。不支援時回報 pm1，不要自行改用別的機制。

### 分析 session 的模式

主規格同一個 Scenario 要求 `session/set_mode` 選 `default`；Go 版分析 session 目前以 `Mode=auto` 選 `acceptEdits`。ClaudeCode `IsolatedAnalysis` session 改選 `default`，其他 session 不變。

## Implementation Contract

- **行為**：主規格「Tool restrictions reach the adapter session」的三個欄位出現在 ClaudeCode 分析 session 的 `session/new`；非分析 session 的 `_meta` 不變。
- **驗收**：
  - acp 單元測試斷言分析 session 的 `session/new` payload 帶上述三欄且保留 `ask=["*"]`。
  - 非分析 session 沒有這三欄。
  - 帶圖片的分析照 design 的結論斷言。
  - 實機冒煙（暫存 DB，30 分鐘時限）：用真的 claude-agent-acp 跑一次分析，提示裡要求讀檔，確認沒有 tool_call 且分析結果正常；跑一次帶圖片的分析，確認讀得到圖。
- **範圍**：只動 ClaudeCode 分析 session。

## Risks / Trade-offs

- [adapter 版本不支援這些選項而靜默忽略] → 先讀 adapter 原始碼確認；冒煙測試驗證。
- [拿掉工具讓帶圖片的分析壞掉] → 依實測結論分流處理；冒煙測試涵蓋。
