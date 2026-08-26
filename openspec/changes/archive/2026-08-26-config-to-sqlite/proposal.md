## Why

執行期設定仍以 `config.yaml` 為唯一來源，但設定 UI 已對使用者隱藏 YAML，專案／記憶／模型清單也已在 SQLite。雙軌讓啟動路徑、備份、與「套用並重啟」綁在檔案上，和桌面設定體驗不一致。現在要把執行期設定也遷到同一顆 SQLite，讓設定與狀態共用一個本機真相來源。

## What Changes

- **BREAKING**：不再以 YAML 檔作為執行期設定來源；CLI／tray 改指向資料庫路徑（或平台預設 DB），不再要求 `config.yaml`。
- SQLite 新增 `app_settings`、`chat_allowed`、`agents` 三表，承載原 `Config` 全部欄位（DB 路徑本身除外）。
- 啟動與設定 API 改從 Store 讀寫並組裝記憶體 `Config`；驗證、secret 遮罩、first-run 範本行為對齊現況。
- 既有 `config.yaml` 僅做一次性 import（若存在），之後可刪除／忽略；不再長期雙寫。
- 更新 tray 預設路徑、README／範本與依賴 YAML 的規格敘述。

## Capabilities

### New Capabilities

- `settings-sqlite-store`: 執行期設定的 SQLite schema、載入／儲存、YAML 一次性遷移、與記憶體 Config 組裝契約

### Modified Capabilities

- `settings-web-ui`: GET／PUT 設定改讀寫 SQLite；移除以 config 檔／`.bak` 為儲存契約的需求
- `windows-tray-mode`: 無參數時預設改為平台資料目錄下的 DB 路徑；setup／設定模式以 DB 存在與否判斷
- `chat-allowlist`: 允許清單來源改為 SQLite；驗證規則不變，規格改寫「來自 config.yaml」的情境
- `permission-bypass-mode`: `bypass_default` 來源改為 SQLite `app_settings`，重開 process 仍以此為準

## Impact

- Affected specs: `settings-sqlite-store`, `settings-web-ui`, `windows-tray-mode`, `chat-allowlist`, `permission-bypass-mode`
- Affected code:
  - New: `src/db/settings.rs`（或同等 Settings 讀寫模組）
  - Modified: `src/db/schema.sql`, `src/db/store.rs`, `src/config.rs`, `src/settings/handlers.rs`, `src/settings/tests.rs`, `src/main.rs`, `src/desktop/`（tray 預設路徑）, `config.example.yaml`, `README.md`
  - Removed: 執行期對 `config.yaml` 的依賴（範本檔可改為遷移說明或刪除，實作時定案）
