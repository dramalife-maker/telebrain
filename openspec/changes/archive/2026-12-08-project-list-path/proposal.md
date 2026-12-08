## Why

擁有者 2026-12-08 發現：`send_file` 的 `path` 必須是已啟用專案內的絕對路徑，但 `project_list` 每行只有 `名稱 [唯讀/可寫] 描述`（services/mcp/general_tools.go:200），AI 不知道專案在哪個資料夾，只能猜路徑。另外沒有專案時的回覆還寫「沒辦法派工」，派工（`/task`）早已移除。

## What Changes

- `project_list` 改回傳 JSON（比照 `mytodo_type_list`）：`{"projects":[{"name","path","writable","description"}]}`，path 為絕對路徑。擁有者 2026-12-08 決定改成結構化。
- 沒有專案時回 `{"projects":[],"hint":"還沒有註冊任何專案。可以用 project_propose 提議一個。"}`（拿掉「派工」）。
- `project_list` 工具說明補一句「回傳的路徑可直接用來組 send_file 的 path」。

## Non-Goals

- 新增 project_get 或 agent 可存取清單工具。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `go-mcp-tools`：新增「project_list shows each project's path」。

## Impact

- Affected specs: go-mcp-tools
- Affected code: services/mcp/general_tools.go（`ProjectList`）、services/mcp/server.go（工具說明）
- 測試：services/mcp 測試、contract-tests 中 project_list 的期望文字