## Why

擁有者 2026-12-10 決定「建議一鍵代發」不再是實驗功能：直接內建開放，設定頁不再提供開關。

## What Changes

- 移除設定 `features.advice_send`：registry、Config 欄位、儲存 DTO、設定頁實驗區的開關、首次設定範本。
- 控制台與 Mini App 一律依既有條件顯示「送出」「代問」按鈕；`POST /api/inbox/advice/{id}/send` 不再因開關回 403 `建議一鍵代發未開啟`。
- migration 刪除 app_settings 殘留的 `features.advice_send` 列。

## Non-Goals

- 改變代發本身的確認流程、限流或送出路徑。
- `features.advice_auto_ask` 等其他實驗開關。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `advice-send`：移除「Advice sending is an opt-in experiment」，新增「Advice sending is always available」。

## Impact

- Affected specs: advice-send
- Affected code: domain/settings（config.go、registry.go、testdata/first_run_config.json）、application/settings（dto、save_config）、controllers/settings（dto）、application/inbox/query/advice_send_feature.go、domain/inbox/advice_outbound.go（AdviceSendSwitch、ErrAdviceSendDisabled）、controllers/inbox/advice_send.go、cmd/server（wire）、cmd/rdbms/migrate（刪列 migration）、views/index.html、views/js/settings/form.js、views/js/inbox/send.js、views/js/shared/advice-send.js、views/mini/send.js、docs/design/frontend.md、AGENTS.md
- 測試：上列單元測試、contract-tests/inbox_advice_send_test.go、scripts/test-views.cjs、scripts/test-mini.cjs