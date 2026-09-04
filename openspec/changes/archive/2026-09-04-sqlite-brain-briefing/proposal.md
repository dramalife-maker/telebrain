## Why

Brain 開場 `briefing` 目前硬編碼在 `brain.rs`，使用者若要調整協調者行為只能改程式／重編。把模板放到 SQLite（並經 Settings UI 編輯）後，本機即可調整，不必碰原始碼。

## What Changes

- `app_settings` 新增可空欄位存放 brain briefing 模板（例如 `brain_briefing`）。
- 開新／重建 main-chat brain session 時，從 SQLite 讀模板組 briefing；NULL／空白則用內建預設字串。
- 「可用的 agent」清單仍由程式依 enabled agents 組裝；模板可含 `{{agents}}` 佔位符，若無則將 agent 段接在文末。
- Settings Web UI 提供多行編輯；存檔後只影響之後新建／rebuild 的 session（含 `/reset`、TTL 重建），不重送現行 session。
- 既有庫以 `ensure_column` 升級；內建預設須維持現行產品契約所需的 briefing 要點（FYR、memory 工具、richMessage 等）。

## Capabilities

### New Capabilities

- `brain-briefing-settings`: Brain briefing 模板的儲存、組裝（含 agent 注入）、預設後備與生效時機。

### Modified Capabilities

- `settings-sqlite-store`: `app_settings` 新增 briefing 模板欄位並納入 load／save。
- `settings-web-ui`: Settings 頁可檢視與編輯該模板。

## Impact

- Affected specs: `brain-briefing-settings`（新）、`settings-sqlite-store`、`settings-web-ui`
- Affected code:
  - Modified: `src/db/schema.sql`, `src/db/store.rs`, `src/db/settings.rs`, `src/config.rs`, `src/brain.rs`, `src/settings/handlers.rs`, `src/settings/page.html`, `src/settings/tests.rs`
  - Related tests: `src/brain.rs` briefing 相關單元測試

