## Why

`profile-model-catalog` 目前只能整批刷新／整批重播種模型清單，操作者無法把某個 profile 底下不想用的模型從 Agent 設定的下拉選單裡拿掉，也看不到目前快取裡實際有哪些模型、以及要手動觸發 CLI 刷新只能靠 API 直接呼叫（設定頁上完全沒有對應的按鈕或畫面）。

## What Changes

- `agent_models` 表新增 `enabled` 欄位（預設啟用），既有資料庫透過既有的 `ensure_column` migration 路徑補欄位。
- `seed_models()`（claude-code 的內建清單重播種，每次開啟 store 都會跑）與 `refresh_cli_models()`（cursor/kiro/codex 的 CLI 刷新）都改成保留既有列 `enabled` 狀態的 upsert：同一個 `model_id` 只更新 `label` 等其他欄位，新清單裡消失的 `model_id` 整列刪除，新出現的 `model_id` 預設啟用。
- `GET /api/models` 回應的每筆模型物件新增 `enabled` 欄位。
- 新增 `PUT /api/models/toggle`，body 為 `{ profile, model_id, enabled }`，更新指定模型的啟用狀態。
- 設定頁 Agent 分類最上方新增一個「模型清單」區塊，跟既有的 Agent 列表分開：固定列出 `claude-code`／`cursor`／`kiro`／`codex` 四個 profile；`claude-code` 沒有刷新按鈕、進入 Agent 分類即常駐顯示其快取清單；其餘三個各自一個「刷新」按鈕（呼叫 `GET /api/models?profile=<name>&refresh=1`），初始空白、要手動點才載入。每個 profile 的清單用小表格呈現 `model id / label / 來源(seed｜cli) / 啟用 checkbox`，停用的模型仍顯示在清單中（不隱藏），checkbox 切換即呼叫 `PUT /api/models/toggle`。刷新按鈕按下期間顯示 loading 狀態並停用；刷新失敗時保留刷新前的舊清單內容並顯示錯誤文字，不清空清單。
- 既有 Agent 列表每一列的模型下拉選單（`populateModelSelect`）改成只列出該 profile `enabled = true` 的模型；若該列目前設定的模型剛好是已停用的，仍保留在選單選項中，不讓既有設定憑空消失。

## Non-Goals (optional)

- 不支援手動新增或刪除一筆假的 model row；模型清單只能透過 seed（claude-code）或 CLI 刷新（cursor/kiro/codex）產生，操作者只能切換 `enabled`。
- 不改變 `refresh=1` 既有的「依設定檔中該 profile 實際 command 刷新」邏輯。
- 不新增刪除/清空整個 profile 快取的操作。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `profile-model-catalog`: `agent_models` 新增 `enabled` 欄位；seed 與 CLI 刷新改為保留 `enabled` 狀態並清除消失列的 upsert 邏輯；新增 `PUT /api/models/toggle` 端點；`GET /api/models` 回應每筆模型多帶 `enabled`。
- `settings-web-ui`: Agent 分類新增可刷新／檢視／逐筆啟用停用的「模型清單」區塊；既有 Agent 列表的模型下拉選單改為只列出啟用中的模型（但保留目前已選的停用值）。

## Impact

- Affected specs: profile-model-catalog, settings-web-ui
- Affected code:
  - Modified: src/db/schema.sql, src/db/store.rs, src/settings/handlers.rs, src/settings/page.html, src/settings/tests.rs
