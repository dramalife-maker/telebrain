## 1. 共用元件

- [x] 1.1 實作「刪除用共用確認框」與「Shared confirmation dialog」：抽出 `openConfirmDialog()`，套用確認框改用它且行為不變。驗證：既有套用確認框測試通過；新增瀏覽器測試涵蓋自訂標題、Esc 取消後焦點回到觸發按鈕、`alternative` 按鈕觸發回呼。

## 2. 聊天與收件匣

- [x] 2.1 實作「允許的聊天在聊天分組內以清單呈現」與「Allowed chat list」：收合列摘要、編輯展開、刪除確認框、空清單維持一列空白展開列、驗證錯誤所在列自動展開。驗證：瀏覽器測試涵蓋摘要文字、取消刪除列仍在、確認刪除後儲存 payload 不含該聊天、`thread_ids [null]` 與話題驗證的既有測試仍通過。[after: 1.1]
- [x] 2.2 實作「收件匣白名單成為獨立分組」與「Inbox whitelist group」：新增 `whitelist` 分組與 `section=whitelist`、私訊／群組分頁與數量、從最近對話挑選、「新加入」標記、收件匣規則的「管理白名單 →」入口。驗證：瀏覽器測試涵蓋分頁數量、從最近對話加入後儲存 payload 含該項且最近清單移除、未連線時顯示提示；既有白名單測試通過。[after: 2.1]
- [x] 2.3 實作「個人帳號以先讀後改列呈現」與「Personal account row」：顯示連線狀態，按「登入」或「重新登入」展開既有步驟。驗證：瀏覽器測試涵蓋已連線、需要重新登入、未設定三種狀態文字，以及展開後既有登入流程測試仍通過。[after: 2.2]

## 3. Agent 與模型

- [x] 3.1 實作「Agent 清單可搜尋、展開」與「Agent list」：搜尋、展開、編輯、停用／啟用、刪除確認框與「改為停用」、新增 agent、生效方式文字。驗證：瀏覽器測試涵蓋搜尋「擅長」文字、停用後計數加 1、刪除取消與確認、改為停用、新增 agent 後儲存 payload 含新項。[after: 1.1]
- [x] 3.2 實作「模型改為 profile 分頁」與「Model catalog view in Models section」：分頁、搜尋、顯示全部、刷新目錄、已啟用計數、「已生效」提示，載入規則不變。驗證：改寫既有模型目錄測試的操作方式，預期不變；新增測試涵蓋預設只列已啟用、顯示全部時停用項標示停用、搜尋、成功勾選顯示「已生效」。[after: 3.1]

## 4. 分組與文件

- [x] 4.1 更新分組清單與「Settings page left navigation」、「Settings group list」：加入收件匣白名單分組與其摘要，搜尋涵蓋集合項目名稱（聊天名稱、agent 名稱、模型 id）。驗證：`src/settings/tests.rs` 與瀏覽器測試斷言八個分組順序、URL `section=whitelist` 可還原、搜尋 agent 名稱命中 Agent 分組。[after: 2.3, 3.2]
- [x] 4.2 更新 `docs/design/frontend.md` 與 `docs/design/implementation-gap.md`。驗證：內容審閱，列出的檔案都存在。[after: 4.1]
- [x] 4.3 跑完整檢查。驗證：`cargo fmt --check`、完整 `cargo test`、`cargo clippy --all-targets`（無新增警告）、`node scripts/test-control-panel.cjs`、`git diff --check` 全數通過。[after: 4.2]
- [x] 4.4 真實後端驗收：在 1440／1024／390 截圖各集合分組，確認無水平溢出、無 console 錯誤；只做展開、搜尋、切換分頁、取消，不得儲存、套用或勾選正式模型。驗證：附截圖路徑。[after: 4.3]
