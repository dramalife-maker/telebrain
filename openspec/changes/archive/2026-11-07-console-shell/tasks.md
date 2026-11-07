## 1. 待套用旗標

- [x] 1.1 實作「待套用旗標存於 supervise 範圍的 AtomicBool」：`SettingsState` 新增 `settings_pending_apply`，`GET /api/status` 回傳布林值，`PUT /settings/api/config` 成功時設為 true、驗證失敗與寫入失敗時不變。完成「Coarse runtime status」的 API 契約。驗證：`src/settings/tests.rs` 新增案例涵蓋初始 false、儲存成功後 true、驗證失敗維持 false，`cargo test --lib settings` 通過。
- [x] 1.2 在 `supervise` 建立唯一的旗標實例，傳給 `run_setup_mode` 與完整 runtime 的 `SettingsState`；完整 runtime 就緒時（`on_ready`）清除。套用失敗轉入設定模式時旗標保持 true。驗證：`cargo test` 與 `cargo clippy` 通過；套用成功清除、套用失敗保留由任務 5.2 以真實後端確認。[after: 1.1]

## 2. 外觀 tokens

- [x] 2.1 實作「tokens 映射到現有 CSS 變數」與「字型不載入外部資源」：`:root` 依「Console design tokens」的色彩、圓角、字級換值並補缺的變數，字型堆疊改為規格值，`:focus-visible` 改為 2px 外框＋2px offset，動畫移入 `prefers-reduced-motion: no-preference`。刪除 `catalogue theme` 中衝突的覆寫，並將寫死的舊色值（`#5f1515`、`#fbeae7`、`#e9f2ea`、`#e3c9c4`）與 10px、11px 字級換掉。驗證：`src/settings/tests.rs` 斷言 `PAGE_HTML` 含規格 token 值、不含舊色值與 `https://fonts`，既有 `node scripts/test-control-panel.cjs` 通過，並以截圖檢查每個工具無舊酒紅色。

## 3. 頂部外殼

- [x] 3.1 實作「頂部導覽沿用現有工具識別」與「Top navigation bar」：`.top-bar` 成為 `.shell` 直接子元素，依序放品牌、`nav.tools`、右側狀態群組；導覽維持五項與 `data-tool`（「導覽先維持五項」）；大腦標籤文字改為 `大腦 <agent> · <model>`，`#brain-current` 不變。內容捲動時頂部列不動，390 寬度換行不溢出。驗證：更新 `scripts/test-control-panel.cjs` 的導覽與 390 寬度檢查，新增 `#brain-indicator` 文字斷言，全數通過。[after: 2.1]
- [x] 3.2 實作「頁面操作列放在頂部列下方」：`.page-actions` 移到 `.workspace` 第一列，Save／Apply 與新增待辦的顯示條件不變，捲動分區內容時仍可見，完成「Settings page left navigation」的操作位置要求。驗證：`scripts/test-control-panel.cjs` 新增捲到 System 分區底部後 `#save`、`#apply` 仍在視窗內的斷言。[after: 3.1]
- [x] 3.3 實作「Persistent status region」的外觀與「前端待套用狀態以後端為準」：`#shell-runtime` 顯示 運行中／設定模式／無法連線／連線中… 與對應色點；`#shell-settings` 改為按鈕，只在未儲存或待套用時顯示，點擊開啟設定；`refreshStatus` 以 `settings_pending_apply` 更新 `pendingApply`，`load()` 不再重設。驗證：`scripts/test-control-panel.cjs` 的 mock `/api/status` 回傳此欄位，新增案例涵蓋重新整理後仍顯示待套用、未儲存優先、無變更時隱藏、點擊前往設定、請求失敗保留最後值；既有 `/服務運行中/` 斷言改為 `/運行中/`。[after: 1.1, 3.1]
- [x] 3.4 實作「Runtime info label」與「已運行時間只顯示兩個單位」：新增右下固定的 `<footer aria-label="運行資訊">`，首次成功前隱藏、失敗時保留最後值，排程抽屜開啟時被覆蓋；`formatUptime` 依規格範例表輸出，總覽共用。驗證：`scripts/test-control-panel.cjs` 以範例表逐列斷言文字，並確認標籤不在 `role="status"` 內、抽屜開啟時 `elementFromPoint` 不命中標籤。[after: 3.3]

## 4. 雙欄版型

- [x] 4.1 實作「雙欄版型以 list-detail 類別提供」與「List-detail layout」：新增 `.list-detail` 系列類別，套用到 `#view-data` 與 `#view-settings .main`，`nav.side` 改為左欄；800px 以上兩欄各自捲動，以下堆疊同捲。`[data-section]`、`[data-data-section]`、`view-*` 識別不變。驗證：`scripts/test-control-panel.cjs` 新增 1440 寬度捲動 `.main-body` 時左欄位置不變、390 寬度左欄在右欄上方且無水平溢出的斷言。[after: 3.2]

## 5. 整體驗收

- [x] 5.1 確認既有行為不變：`view`／`section` 網址與舊網址對應、抽屜 `inert` 含頂部列、日誌輪詢、未儲存警告、首次設定簡易模式。驗證：`cargo test`、`cargo clippy`、`node scripts/test-control-panel.cjs` 全數通過，報告貼出結果。[after: 1.2, 2.1, 3.2, 3.3, 3.4, 4.1]
- [x] 5.2 以 `restart-telebrain` 重啟真實後端，在 1440／1024／390 三種寬度逐工具檢查：無水平溢出；頂部列、Save、Apply、運行資訊標籤可見且不互相遮擋；標籤未遮住各捲動區最後一列內容；儲存後重新整理仍顯示「已儲存待套用」，套用成功後消失，在使用暫存資料庫另開的設定模式實例上，以已被佔用的 MCP port 使套用失敗時，`settings_pending_apply` 仍為 true；不得在正式實例或 `telebrain.db` 上製造套用失敗。驗證：附各寬度截圖與檢查結果。[after: 5.1]
