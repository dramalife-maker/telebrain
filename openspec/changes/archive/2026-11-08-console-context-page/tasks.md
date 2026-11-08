## 1. 骨架與網址

- [x] 1.1 實作「情境以 URL 分區值表示」、「Navigation state lives in the URL」與「Top navigation bar」的標籤：導覽標籤改「情境」，`section` 支援 `memories`、`sessions`、`global`、`project-<id>`、`chat-<chat_id>`，舊值與找不到的情境依 design 對應。驗證：更新 `scripts/test-control-panel.cjs` 的網址對照表，新增找不到的專案退回 `memories` 的案例；`src/settings/tests.rs` 的導覽標籤斷言改為「情境」。
- [x] 1.2 實作「聊天清單來源」與「Context list」：左欄四組、搜尋、專案「可寫」「停用」標記、聊天摘要。驗證：瀏覽器測試涵蓋分組順序、搜尋聊天名稱只剩該聊天、未在允許清單但有記憶的聊天也出現。[after: 1.1]

## 2. 情境內容

- [x] 2.1 實作「專案設定立即生效」與「Project context」：啟用切換、先讀後改的路徑、別名、說明、系統提示，相關對話紀錄，刪除專案確認框，無記憶區塊。驗證：瀏覽器測試涵蓋修改說明送出 PUT 並顯示「已生效」、失敗保留輸入、刪除取消後專案仍在、專案頁不含記憶區塊。[after: 1.2]
- [x] 2.2 實作「可寫開啟前確認」與「Writable confirmation」：風險區塊、開啟時確認框寫出名稱與路徑、取消不送出、關閉不需確認。驗證：瀏覽器測試涵蓋三種情況的請求內容；若共用確認框尚未存在，於此任務建立 `openConfirmDialog()` 並測試 Esc 回焦點。[after: 2.1]
- [x] 2.3 實作「記憶依情境顯示與新增」與「Memory by context」：全域與聊天情境的記憶清單、新增範圍即目前情境、先讀後改編輯、刪除確認框；總覽記憶標示情境並可跳轉。驗證：瀏覽器測試涵蓋聊天情境新增送出該 `chat_id`、全域新增送出 null、總覽點擊情境跳轉、既有記憶增修刪測試通過。[after: 2.2]
- [x] 2.4 實作「對話紀錄依情境篩選」：專案、聊天、總覽三種篩選與表格欄位，時間以使用者時區顯示。驗證：瀏覽器測試以 fixture 斷言三種情境的列數與欄位。[after: 2.3]

## 3. 清理與文件

- [x] 3.1 移除舊的三分頁結構（`data-data-section`、`#view-memory`、`#view-project`、`#view-session` 及只為它們存在的程式與樣式），刪除前確認沒有引用。驗證：`grep -rn "data-data-section" src scripts` 無結果；完整瀏覽器測試通過。[after: 2.4]
- [x] 3.2 更新 `docs/design/frontend.md` 的 data 檔案說明與 `docs/design/implementation-gap.md` 的情境頁項目。驗證：內容審閱，列出的檔案都存在。[after: 3.1]
- [x] 3.3 跑完整檢查。驗證：`cargo fmt --check`、完整 `cargo test`、`cargo clippy --all-targets`（無新增警告）、`node scripts/test-control-panel.cjs`、`git diff --check` 全數通過。[after: 3.2]
- [x] 3.4 真實後端驗收：1440／1024／390 截圖各情境，確認無水平溢出、無 console 錯誤；只瀏覽、搜尋、展開與取消，不得新增、修改、刪除正式資料，不得切換正式專案的可寫或啟用。驗證：附截圖路徑。[after: 3.3]
