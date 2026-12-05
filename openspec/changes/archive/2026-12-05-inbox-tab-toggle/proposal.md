## Why

不再用控制台看收件匣的使用者，頂端仍一直顯示「收件匣」頁籤。擁有者希望在設定 → 收件匣加一個開關，讓使用者自己決定要不要隱藏這個頁籤，預設顯示。

## What Changes

- 新增設定 `inbox.show_tab`（布林，預設 true），在 `domain/settings/registry.go` 註冊，隨設定表單儲存。
- 設定 → 收件匣最上方新增開關「在頂端顯示收件匣頁籤」；儲存後立即生效，不需要重啟 telebrain，也不標成待套用。
- 關閉時頂端「收件匣」頁籤與其未處理數字一起隱藏；直接用網址開收件匣頁時仍可使用。收件匣的擷取、摘要、建議與 Telegram 通知都不受影響。

## Non-Goals

- 不停用收件匣功能本身。
- 收件匣停用時不自動隱藏頁籤（擁有者未要求）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `settings-web-ui`: 新增「Inbox tab visibility」。

## Impact

- Affected specs: settings-web-ui
- Affected code: domain/settings/registry.go, domain/settings（Config 結構）, views/index.html, views/js/settings/form.js, views/js/settings/actions.js, views/js/settings/readfirst.js, views/js/shell/nav.js, scripts/test-views.cjs, contract-tests（設定 round-trip）, CHANGELOG.md
- 新增 1 個 app_settings key（擁有者已知悉，2026-12-05）

