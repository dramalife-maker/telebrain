## 1. 待套用旗標

- [x] 1.1 實作「以純函式包裝旗標的清除與還原」：`src/main.rs` 新增 `take_pending_apply` 與 `restore_pending_apply`。舊值 true 時還原為 true；舊值 false 時不動旗標，所以已是 true 的旗標不會被改回 false。驗證：`src/main.rs` 的 tests 新增案例涵蓋清除回傳舊值、舊值 true 還原、舊值 false 不覆蓋啟動期間新存的 true；`cargo test --bin telebrain` 通過。
- [x] 1.2 實作「啟動失敗時還原待套用旗標」與「Coarse runtime status」的啟動失敗行為：`supervise` 的 `on_ready` 改用 `take_pending_apply` 記下舊值，`App::run` 回傳 `Err` 時在進入 `run_setup_mode` 前呼叫 `restore_pending_apply`，每輪迴圈重設舊值。驗證：`cargo test`、`cargo clippy` 通過；隔離實例由任務 3.2 確認。[after: 1.1]

## 2. 前端修正

- [x] 2.1 實作「狀態文字改用 dirty-text 色票」與「Console status text contrast」：頁面操作列的未儲存文字改用 `--dirty-text`，並實作「狀態膠囊改用色票變數並清除舊側欄規則」的色票部分：膠囊改用 `--pending-*`、`--dirty-*`，設定模式色點改用 `--warn`，`--warn` 不再用於文字。驗證：`scripts/test-control-panel.cjs` 新增案例，斷言未儲存文字計算色為 `rgb(124, 45, 18)`，且覆寫 `--pending-bg` 後膠囊背景跟著改變。
- [x] 2.2 實作「模型下拉選單套用等寬字型」與「Model selects use the monospace font」：Brain、Agent 列、排程抽屜的模型下拉計算字型都是 `--font-mono`，移除對不到元素的 `input` 與 `db_path` 選擇器。驗證：`scripts/test-control-panel.cjs` 新增案例逐一斷言三處 `font-family` 含 `JetBrains Mono`。[after: 2.1]
- [x] 2.3 實作「捲動行為依減少動態設定」與「Scrolling respects reduced motion」：按「新增待辦」的捲動在減少動態時使用 `auto`，其餘使用 `smooth`。驗證：`scripts/test-control-panel.cjs` 新增案例，以 `reducedMotion: 'reduce'` 的 context 點擊 `#add-todo-action`，攔截 `scrollIntoView` 的參數，斷言 `behavior` 為 `auto`；`no-preference` 時為 `smooth`。[after: 2.2]
- [x] 2.4 完成「狀態膠囊改用色票變數並清除舊側欄規則」的清除部分：刪除基礎與 900px、640px 斷點內已無作用的 `nav.tools`、`.app-brand`、`#shell-status` 規則，以及 `.top-bar` 系列中只為抵銷它們的宣告。驗證：刪除前後在 1440／1024／390 比對五個工具的截圖，版面相同；`node scripts/test-control-panel.cjs` 全數通過。[after: 2.3]

## 3. 整體驗收

- [x] 3.1 確認既有行為不變：導覽、待套用顯示、抽屜 `inert`、日誌輪詢、首次設定。驗證：`cargo fmt --check`、`cargo test`、`cargo clippy`、`node scripts/test-control-panel.cjs` 全數通過，報告貼出結果。[after: 1.2, 2.4]
- [x] 3.2 以 repo 外的暫存資料庫另開隔離實例，先儲存空閒 MCP port 與假 bot token 再套用，確認 log 的設定模式原因是 `chat.start` 或 `preflight` 失敗，且新的設定模式 listener 回傳 `settings_pending_apply: true`、頁面顯示「已儲存待套用」。驗完關閉實例並刪除暫存資料。不得使用 `telebrain.db` 或 8766 正式實例製造失敗。驗證：附 log 片段、API 回應與截圖路徑。[after: 3.1]
- [x] 3.3 以 `restart-telebrain` 的 psmux 路徑重啟真實後端，確認 `/api/status` 為 `running`、`settings_pending_apply: false`，並在 1440／1024／390 檢查無水平溢出。驗證：附 API 回應與截圖路徑。[after: 3.2]
