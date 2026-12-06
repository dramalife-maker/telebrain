## Why

擁有者 2026-12-06 要求自動檢查更新改成每小時一次，新版發布後更快在頂端看到提示。GitHub 未驗證 API 每小時上限 60 次，每小時一次遠低於限制。

## What Changes

- 自動檢查間隔由 6 小時改為 1 小時；啟動後 30 秒先檢查一次不變，開關關閉時不排程不變。

## Non-Goals

- 讓使用者自訂間隔。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `desktop-self-update`：「Update check against GitHub stable releases」的間隔改為 1 小時。

## Impact

- Affected specs: desktop-self-update
- Affected code: services/desktop/selfupdate/schedule.go, CHANGELOG.md
