## 1. 大腦 API

- [x] 1.1 實作 `GET /api/brain` 與 Brain indicator shows the actual home session agent 的 API 部分（設計決策：大腦資訊由新 API 提供）：主場有 session 紀錄時回 `source: session`，否則回 `source: config`，模型依規則解析，無 store 時回 HTTP 200 與 null，讀取失敗回 HTTP 500。驗證：`src/settings/tests.rs` 新增 `/api/brain` 的 session、config、setup、已停用 agent 測試，`cargo test --lib settings::` 通過。

## 2. 網址與工具路由

- [x] 2.1 實作 Navigation state lives in the URL（設計決策：工具與子分頁由 view 與 section 表示；舊 view 值在載入時轉換為新位置）：切換工具或子分頁時更新 `view`、`section` 且不新增瀏覽紀錄，舊 `view` 值與未知值依對照表解析。驗證：瀏覽器逐列開啟 Example: legacy view values 的 6 個網址，再開 `/?view=data&section=nope` 確認落在記憶。[after: 3.1]
- [x] 2.2 實作 Overview is the default landing tool（設計決策：路徑與預設工具）：`/` 進總覽，`/settings` 進設定，尚無已存設定時改進簡易模式。驗證：`src/settings/tests.rs` 檢查頁面含對應分支，瀏覽器確認 `/` 與 `/settings`，首次狀態以空資料庫的 `--console` 實例確認。[after: 2.1]

## 3. 外殼與導覽

- [x] 3.1 依 App-level tools 把頂層導覽改為總覽、排程、資料、設定四項（設計決策：導覽項目隨內容上線），狀態頁改為總覽，顯示模式、版本、已運行時間與設定模式原因。驗證：更新 `page_html_含五分類且不含禁用文案` 與 `page_html_含專案工具` 的順序斷言，測試通過，瀏覽器確認僅四項且順序正確。
- [x] 3.2 實作 Data tool groups stored records：記憶、專案、對話紀錄移入資料工具子分頁，預設記憶，三者原有列表與編輯行為不變。驗證：瀏覽器切換三個子分頁，確認各自載入清單，`cargo test --lib settings::` 通過。[after: 3.1]
- [x] 3.3 實作 Settings page left navigation 與 Coarse runtime status、Daily log tail 的新位置（設計決策：日誌作為設定子分頁）：設定子分頁為聊天、收件匣規則、大腦、Agent、模型、系統、日誌，日誌僅在可見時輪詢且簡易模式不顯示。驗證：瀏覽器 Network 確認離開日誌後不再請求 `/api/logs`，測試通過。[after: 3.1]
- [x] 3.4 依移除 Desktop template browsing tool 刪除範本頁、相關 CSS 與 JS，將排程頁的說明與空狀態文案改為「新增排程請在 Telegram 告訴大腦」，`/api/schedule-templates` 保留。驗證：以 `page_html_不含範本工具` 取代 `page_html_含範本工具`，既有 `apply_schedule_template_*` 測試維持通過。[after: 3.1]

## 4. 頂部列與常駐狀態

- [x] 4.1 新增頂部列（設計決策：儲存與套用移到頂部列）：`#save`、`#apply`、`#settings-state` 移入頁面動作區，保留 id 與行為，僅設定工具顯示。驗證：瀏覽器確認其他工具沒有儲存與套用，長頁捲動時頂部列不動，既有設定狀態測試通過。[after: 3.3]
- [x] 4.2 實作 Brain indicator shows the actual home session agent 的畫面部分與 Persistent status region（設計決策：常駐狀態與大腦共用同一輪詢）：所有工具都顯示 bot 狀態、變更狀態與大腦，每 3 秒更新，失敗時顯示無法連線或大腦未就緒，點大腦到設定的大腦子分頁。驗證：瀏覽器在排程頁確認顯示；攔截 `/api/status` 與 `/api/brain` 失敗確認文案並於恢復後更新。[after: 1.1, 4.1]
- [x] 4.3 實作 Shell stays inert behind the schedule drawer：排程抽屜開啟時，導覽、頂部列與狀態區皆為 inert，關閉後恢復。驗證：瀏覽器開啟抽屜，連按 Tab 確認焦點不離開抽屜，按 Esc 後焦點回到原處。[after: 4.2]
- [x] 4.4 依 Accessible responsive control panel 與設計決策「窄視窗的狀態與導覽」調整版面：390px 時導覽、狀態區、大腦、儲存、套用與欄位都可及且不裁切。驗證：瀏覽器在 1440、1024、390px 截圖檢查，並確認無文件層級水平溢位。[after: 4.2]

- [x] 4.5 區分大腦設定中的目前主場 session 與預設 Agent：唯讀狀態沿用頂部輪詢，原欄位改名「預設 Agent」，API 失敗與恢復均同步顯示，保留表單與未儲存編輯。驗證：`scripts/test-control-panel.cjs` 覆蓋切換、null 模型、null agent、連線失敗、恢復與儲存 payload。

## 5. 收尾

- [x] 5.1 完整驗收：`cargo test --lib`、`cargo fmt --check` 通過；重啟 telebrain 後以真實後端確認總覽、資料、設定、Telegram `/agent` 切換後大腦指示更新；執行 impeccable detect 於 `src/settings/page.html` 並處理發現。[after: 2.2, 3.2, 3.4, 4.3, 4.4]

已驗證：`cargo test --lib`（844 passed、1 ignored）、`cargo fmt --check`、`git diff --check`、`spectra validate control-console-shell`、impeccable detect（0 findings），以及 `scripts/test-control-panel.cjs` 的 13 組瀏覽器驗證（含 1440／1024／390px、舊網址、輪詢恢復、抽屜焦點與儲存／套用）。獨立 `--console` 執行檔搭配空資料庫的真實 HTTP 首次設定驗證通過。獨立審查與複審完成；首次設定大腦捷徑白名單保留及狀態朗讀區避免重複更新的回歸測試通過。

正式 runtime 已在 psmux `telebrain:0.0` 以原指令 `cargo run -- --console telebrain.db` 正常收工、重新編譯與啟動。真實後端瀏覽器驗證通過：總覽、資料三個子分頁、設定大腦分頁、運行狀態與 `/api/brain`；目前大腦來源為主場 session。使用者已實際確認 Telegram `/agent` 切換後頂部名稱更新，並回報大腦分頁混淆目前值與預設值；4.5 已修正。修正後已再次於 psmux 重啟，真實瀏覽器確認目前值 `kiro / claude-haiku-5.5`、預設 Agent `claude-code`，輪詢後表單仍無未儲存變更。
