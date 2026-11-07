## Why

控制台設計已定案（`docs/design/console.md`），但目前外殼仍是左側導覽加舊配色，後續每一頁改版都要依賴新的版型與外觀 tokens。另外「已儲存待套用」只存在前端變數，重新整理或換分頁就消失，操作者會以為設定已生效。

## What Changes

- 以 `console.md` 第 4 節的外觀 tokens 取代現有配色、字型堆疊、圓角與字級。
- 導覽由左側改為頂部：`telebrain`、現有五個工具，右側為全站狀態。
- 頂部右側顯示 bot 狀態（運行中／設定模式／無法連線）、設定變更狀態（僅在有未儲存或待套用時顯示，點擊前往設定）、大腦標籤 `大腦 <agent> · <model>`。
- 新增右下角固定的版本與已運行時間標籤。
- 新增清單 → 詳情雙欄版型，先套用到「資料」與「設定」現有的內層導覽；窄螢幕自動堆疊。
- 「儲存／套用並重啟」與「新增待辦」由頂部列移到其下方的頁面操作列。
- `GET /api/status` 新增 `settings_pending_apply`，由後端記錄已儲存但尚未套用的狀態，重新整理與跨分頁都看得到。

## Non-Goals (optional)

範圍排除與取捨記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `control-console-shell`：新增頂部導覽列、外觀 tokens、運行資訊標籤與雙欄版型；全站狀態改放頂部，並以後端旗標判斷待套用。
- `desktop-app-shell`：`GET /api/status` 回應新增 `settings_pending_apply`。
- `settings-web-ui`：「儲存」「套用」的位置由頂部列改為頁面操作列，設定分類改為左欄清單。

## Impact

- 前端：`src/settings/page.html`（CSS tokens、外殼結構、狀態輪詢、`formatUptime`）
- 後端：`src/settings/state.rs`、`src/settings/handlers.rs`、`src/main.rs`（`SettingsState` 新欄位、`supervise` 的生命週期）
- 測試：`src/settings/tests.rs`、`scripts/test-control-panel.cjs`
- API：`GET /api/status` 新增欄位，向後相容
- 無資料庫 migration、無新相依套件
