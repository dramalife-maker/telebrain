## Context

`services/desktop/selfupdate/schedule.go` 的 `CheckInterval = 6 * time.Hour`，由 `cmd/server/tray_windows.go` 傳給 `Manager.Run`。

## Decisions

- `CheckInterval` 改為 `time.Hour`。排程邏輯不動（`Run` 已以注入間隔測試）。

## Implementation Contract

- **行為**：主規格間隔改為 1 小時。
- **驗收**：`make build`、`make test`、`make linter` 通過；常數值以單元測試斷言為 1 小時。
- **範圍**：只改常數與規格文字。
