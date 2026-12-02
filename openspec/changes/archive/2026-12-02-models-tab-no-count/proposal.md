## Why

使用者 2026-12-02 回饋：設定頁「模型」區的分頁標籤帶數字（例如「Claude Code 13」）是多餘的，分頁內已有「已啟用 N / M」摘要。五號已依使用者要求拿掉（純前端）。主規格 `settings-web-ui` 的「Model catalog view in Models section」仍寫分頁標籤帶已啟用數，需要對齊。

## What Changes

- 模型區分頁標籤只顯示 profile 名稱，不帶數字；已啟用／總數只在分頁內的摘要顯示。其餘行為不變。
- 一併收進五號修正的 CHANGELOG：model-cli-refresh 那一條被 PowerShell 引號吃掉的「agent」「agy」字樣。

## Impact

- 影響規格：`settings-web-ui`。
- 影響程式：`views/js/settings/` 模型區、`scripts/test-views.cjs`、`CHANGELOG.md`。
