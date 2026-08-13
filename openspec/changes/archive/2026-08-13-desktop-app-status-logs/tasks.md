## 1. Status 與 logs API

- [x] 1.1 寫失敗測試：`GET /api/status` 在 runtime 標成 setup 時回 `mode: "setup"` 且 `reason` 非空；標成 running 時 `mode: "running"`、`reason` 為 null（對應設計「狀態 API 只反映 supervise 模式」與需求 Coarse runtime status）。驗證：`cargo test api_status` 失敗，因為路由尚不存在
- [x] 1.2 寫失敗測試：有今日 daily log 檔時 `GET /api/logs` 回 `source: "file"` 且 `text` 為檔尾（超過 64KiB 時截斷）；無 `logs/` 時 `source: "none"`、`text` 空、`notice` 非空（對應設計「紀錄讀當日檔尾，不跟 tracing 訂閱」與需求 Daily log tail）。驗證：`cargo test api_logs` 失敗
- [x] 1.3 在 settings router 加上 `/api/status`、`/api/logs`，`SettingsState` 帶 `RuntimeStatus`，same-origin guard 罩這兩條；實作檔尾讀取。驗證：1.1／1.2 測試通過

## 2. App 殼頁面

- [x] 2.1 寫失敗測試：`GET /` 與 `GET /settings` 皆回 HTML；`PAGE_HTML` 含外層工具「狀態」「紀錄」「設定」（對應設計「單一 app 殼 HTML，view 用 query」、需求 App-level tools、Built-in settings page）。驗證：`cargo test page_html` 與 get `/` 測試失敗或斷言不足
- [x] 2.2 把 `page.html` 改成外層三工具；`?view=` 切換；路徑 `/settings` 預設設定工具；設定工具內沿用四分類與儲存／套用，狀態／紀錄不顯示那兩顆鈕（需求 Settings page left navigation）。驗證：2.1 測試通過；`PAGE_HTML` 仍含「聊天」「大腦」「Agent」「系統」
- [x] 2.3 狀態工具輪詢 `GET /api/status` 顯示設定模式或服務運行中；紀錄工具輪詢 `GET /api/logs` 填入可捲 `<pre>`，可見時間隔不小於 3 秒。驗證：`PAGE_HTML` 含 `/api/status` 與 `/api/logs`；手動切到紀錄看得到測試 log 文字

## 3. Supervise 與 tray 開窗

- [x] 3.1 `run_setup_mode` 寫入 `RuntimeStatus::setup(reason)`，其 router 同樣掛 `/`、`/api/status`、`/api/logs`；`App::run` 在 settings ready 時寫入 running（對應設計「設定模式 listener 也掛 app 殼」、需求 Setup mode on invalid config or port conflict）。驗證：setup 路徑的 `GET /api/status` 測試為 setup；既有 setup／supervise 測試通過
- [x] 3.2 共享開窗 URL 改為 `/?view=settings`（setup）與 `/?view=status`（正常）；tray 選單文案「開啟視窗」；視窗標題「telebrain」（對應設計「開窗 URL 依模式帶 view」、需求 Tray menu、Startup errors surfaced in tray mode、Tray-mode default config location）。驗證：組 URL 的單元測試斷言 query；`src/tray/mod.rs` 選單字串為「開啟視窗」

## 4. 迴歸

- [x] 4.1 全測試通過，設定 API／遮罩／缺檔範本／四分類行為不回退。驗證：`cargo test` 全綠

