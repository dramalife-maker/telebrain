## 1. 偵測接口

- [x] 1.1 實作「getUpdates 不帶 offset」、「偵測結果的形狀」與「可測試的 Telegram 呼叫」：`detect_chats(client, api_url, token)` 呼叫 `getMe` 與 `getUpdates`（`limit=100`、`timeout=0`、`allowed_updates=["message"]`、不帶 `offset`），依 `chat.id` 去重、排除 channel、由新到舊排序。驗證：Rust 測試以本機 mock 伺服器斷言請求參數不含 `offset`、去重與排序、排除 channel、私訊的 `title` 為對方名稱。
- [x] 1.2 實作「偵測只在設定模式開放」、「Token 的處理」、「錯誤對應」與「Setup chat detection endpoint」：新增 `POST /settings/api/setup/detect`，套用同源檢查，執行中回 409，`SECRET_MASK` 改用已儲存 token，錯誤依對應表回應，token 不進 log 與回應。驗證：`src/settings/tests.rs` 涵蓋錯誤對應表每一列，並斷言回應本文與擷取的 log 都不含 token。[after: 1.1]

## 2. 首次設定畫面

- [x] 2.1 實作「家用群組留空時以私訊為主場」與「First-run simple setup form」的送出規則：簡易模式群組空白時以管理員 ID 作為 `group_id` 合成 `allowed`。驗證：瀏覽器測試斷言群組留空時送出的 `chat.group_id` 等於管理員 ID 且 `allowed` 含該鍵；填群組時維持既有合成規則。
- [x] 2.2 實作「首次設定畫面」：兩步驟卡片、token 格式即時檢查、步驟 2 在格式正確前不可操作、偵測按鈕與「偵測中…」、偵測結果 radio、選擇後唯讀填值、「我想手動填寫」、空結果提示、錯誤訊息顯示在步驟 2。驗證：瀏覽器測試以 mock 涵蓋格式錯誤、偵測成功、空結果、選私訊與群組的填值、手動填寫、接口錯誤訊息。[after: 2.1, 1.2]
- [x] 2.3 「儲存並啟動」走既有儲存與套用流程且不顯示套用確認框，成功後顯示完成畫面（主場名稱、前往總覽、繼續調整設定）。既有設定的設定頁不受影響。驗證：瀏覽器測試涵蓋儲存並啟動後的請求順序與完成畫面；既有首次設定與設定頁測試只改操作方式。[after: 2.2]

## 3. 文件與驗收

- [x] 3.1 更新 `docs/design/frontend.md` 與 `docs/design/implementation-gap.md` 的首次設定項目。驗證：內容審閱。[after: 2.3]
- [x] 3.2 跑完整檢查。驗證：`cargo fmt --check`、完整 `cargo test`、`cargo clippy --all-targets`（無新增警告）、`node scripts/test-control-panel.cjs`、`git diff --check` 全數通過。[after: 3.1]
- [x] 3.3 真實驗收：以 repo 外的暫存資料庫啟動設定模式實例，驗證格式錯誤與錯誤 token 的回應，並在 1440／1024／390 截圖首次設定畫面；只有在使用者提供測試 bot token 時才驗證實際偵測，不得使用正式 bot 的 token，也不得讀取 `telebrain.db`。驗完關閉實例並刪除暫存資料。驗證：附截圖路徑與回應內容（不含 token）。[after: 3.2]
