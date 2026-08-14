## Why

第一次開設定仍要面對四分類與 allowlist／Agent 列。不懂 YAML 的人其實只需要 Bot token、管理員、家用群組；其餘已有 first-run 預設。缺的是「只問這三項」的介面，以及儲存時自動補齊 `allowed`。

## What Changes

- `source: template` 時設定工具改為簡易 first-run：只顯示 Bot token、管理員 ID、家用群組 ID
- 儲存前由前端（或 API）用 admin／group 組出一筆 `allowed`（該群組白名單含管理員），其餘欄位沿用範本預設
- 提供「進階設定」切回既有四分類完整表單
- `source: file`（已有設定）維持完整四分類，行為不變

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`: first-run 簡易表單與自動 allowlist；進階設定仍可用完整表單

## Impact

- Affected specs: `settings-web-ui`
- Affected code:
  - New: （無）
  - Modified: `src/settings/page.html`, `src/settings/tests.rs`（必要時 handlers／config）
  - Removed: （無）

