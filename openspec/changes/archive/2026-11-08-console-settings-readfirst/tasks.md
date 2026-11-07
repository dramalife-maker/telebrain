## 1. 秘密欄位提示

- [x] 1.1 實作「秘密欄位提示由後端提供」與「Secret hints in the config response」：`Config::secret_hints()` 回傳三個秘密欄位的末四碼，空值或少於 8 個字元回傳 null；`GET /settings/api/config` 在 `store` 回傳，在 `template` 三者皆 null，不含 `mcp.token`。驗證：`src/config.rs` 與 `src/settings/tests.rs` 新增案例涵蓋有值、空值、短值、`template`，並斷言回應中不含完整 token；`cargo test --lib` 通過。

## 2. 共用骨架

- [x] 2.1 實作「分組清單與搜尋」與「Settings group list」：左欄標題、搜尋、分組標題與每組摘要，右欄標題旁顯示生效方式。驗證：`scripts/test-control-panel.cjs` 斷言分組標題順序、摘要內容、搜尋「摘要時間」只剩收件匣規則且命中列被強調、清空搜尋恢復。
- [x] 2.2 實作「未儲存數量以欄位計算」、「儲存列一次存全部」與「Settings page left navigation」的儲存位置：新增 `settingsChanges()`，右欄底部儲存列與分組「未儲存」標記，`#save` 移到儲存列，移除設定頁的頁面操作列。驗證：瀏覽器測試涵蓋改兩個分組各一欄時 N 為 2 且兩組都標未儲存、捨棄後回到已儲存值、儲存後儲存列消失；既有的儲存與驗證錯誤測試改用新位置後通過。[after: 2.1]
- [x] 2.3 實作「待套用分組只在本分頁記錄」、「套用確認框取代原生 confirm」與「Settings save bar and pending notice」：左欄底部待套用提示與 `#apply`，`role="alertdialog"` 確認框，焦點進出與 Esc；有未儲存編輯時先儲存再套用。驗證：瀏覽器測試涵蓋儲存後提示列出分組、重新整理後只顯示通用文字、確認框可用鍵盤操作、取消不送出 apply；既有套用順序測試通過。[after: 2.2]

## 3. 先讀後改

- [x] 3.1 實作「先讀後改沿用既有輸入元素」與「Read-first settings rows」於聊天分組：Bot token 依 `secret_hints` 顯示並走「更換」，其他欄位走「修改」，確定、取消、驗證錯誤自動展開。驗證：瀏覽器測試涵蓋修改後確定、取消還原、更換 token 後送出新值、未更換時送出遮罩值、驗證錯誤時該列展開。[after: 2.3, 1.1]
- [x] 3.2 將先讀後改套用到收件匣規則的單值欄位（摘要時間、三個保留天數、待辦目的地與其欄位、主動討論建議、`api_hash` 走更換），user-client 登入與白名單區塊維持原樣。驗證：瀏覽器測試涵蓋 select、checkbox、秘密欄位的唯讀顯示與修改。[after: 3.1]
- [x] 3.3 將先讀後改套用到大腦（含長文字 Briefing 的前三行顯示與展開、心跳設定）與系統分組。驗證：瀏覽器測試涵蓋 Briefing 展開、`載入預設` 後標未儲存、系統欄位修改；既有大腦分區「目前使用」與預設值區分的測試通過。[after: 3.2]

## 4. 文件與驗收

- [x] 4.1 更新 `docs/design/frontend.md` 的 settings 檔案說明與 `docs/design/implementation-gap.md` 的設定項目。驗證：內容審閱，列出的檔案都存在。[after: 3.3]
- [x] 4.2 跑完整檢查。驗證：`cargo fmt --check`、完整 `cargo test`、`cargo clippy --all-targets`（無新增警告）、`node scripts/test-control-panel.cjs` 全數通過，`git diff --check` 通過。[after: 4.1]
- [x] 4.3 真實後端驗收：重新整理設定頁，在 1440／1024／390 截圖各分組，確認無水平溢出、無 console 錯誤、Bot token 顯示末四碼；只操作「修改」後「取消」與「捨棄」，不得儲存或套用正式設定。另以 repo 外暫存資料庫的設定模式實例確認首次設定簡易模式不變，驗完刪除暫存資料。驗證：附截圖路徑與檢查結果。[after: 4.2]
