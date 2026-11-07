## 1. 待辦狀態後端

- [x] 1.1 實作「重建 todos 資料表放寬 CHECK」：`schema.sql` 的 CHECK 加入 `doing`，`apply_schema` 新增 `ensure_todos_allow_doing`，對舊表在單一交易內重建，已放寬時略過。驗證：`src/db/store.rs` 新增測試，以舊 schema 建表寫入 `open`、`done`、`cancelled` 各一筆，套用後 `id`、內容、狀態、時間都不變，可寫入 `doing`，重跑不再重建；`cargo test --lib db` 通過。
- [x] 1.2 實作「open 與 doing 都算未完成」與「Todo list API」、「Todo write API」：新增 `list_active_todos`，`GET /api/todos` 回傳 `open` 與 `doing`，`PATCH /api/todos/{id}` 接受 `doing`，錯誤訊息同步更新。驗證：`src/settings/tests.rs` 與 `src/db/userdata.rs` 新增案例，`doing` 待辦出現在 `/api/todos`，`PATCH` 無效狀態仍回 400。[after: 1.1]
- [x] 1.3 實作「行事曆 API 回傳已完成」與「Calendar API」：待辦項目帶 `status`，包含範圍內的 `open`、`doing`、`done`，排除 `cancelled`。驗證：`src/settings/tests.rs` 新增案例逐一斷言四種狀態。[after: 1.2]
- [x] 1.4 實作「新增 mytodo_start 工具」與「Personal todo MCP tools use the mytodo prefix」：`mytodo_list` 預設列出 `open` 與 `doing`，接受 `active`、`doing`；新增 `mytodo_start` 並加入 `src/mcp/tools.rs` 的工具名稱清單。驗證：`src/mcp/tools.rs` 的測試涵蓋 `mytodo_start` 後預設清單仍列出且標 `[doing]`，工具清單含 `mytodo_start`；`cargo test --lib mcp` 通過。[after: 1.2]

## 2. 共用元件

- [x] 2.1 實作「快速新增取代頁內表單」與「Quick add todo」：右下角按鈕與卡片，Enter 送出、Shift+Enter 換行、Esc 關閉，日期選項含今天、明天、選定日、沒有日期，草稿與失敗輸入保留。此任務先新增，不刪舊表單。驗證：`scripts/test-control-panel.cjs` 新增案例涵蓋鍵盤操作、四種日期、失敗保留輸入。[after: 1.3]
- [x] 2.2 實作「取消按鈕與復原提示」與「Undoable todo actions」：底部提示 6 秒消失，完成、取消、快速新增都可復原；復原回到操作前狀態，快速新增的復原改為 `cancelled`。驗證：`scripts/test-control-panel.cjs` 新增案例，涵蓋 `doing` 完成後復原回 `doing`、復原失敗顯示錯誤、提示 6 秒後消失。[after: 2.1]

## 3. 總覽

- [x] 3.1 實作「總覽週列以週一開始」與「Overview week strip」：本週七天取代總覽月曆，顯示項目數與預覽，點選切換下方清單，「回到今天」與「完整月曆」連結。驗證：`scripts/test-control-panel.cjs` 改寫總覽案例，斷言週一開始、切換選定日、回到今天。[after: 2.2]
- [x] 3.2 實作「Today list on Overview」與「狀態控制分工」：逾期、選定日、未排日期分欄，右欄 agent 進行中，選定日含排程與頁內 Enter 新增，勾選框完成，`doing` 顯示 ◐，每列「取消」。驗證：`scripts/test-control-panel.cjs` 涵蓋分欄、`doing` 逾期在逾期欄且保留 ◐、無法解析的 `due_at` 顯示原文。[after: 3.1]
- [x] 3.3 實作「設定模式原因改在總覽頁首」、「Overview is the default landing tool」與「Coarse runtime status」的顯示位置：移除 `.overview-status`，設定模式顯示原因，`src/settings/tests.rs` 中依賴 `status-version`、`status-uptime` 的斷言改對運行資訊標籤。驗證：`cargo test --lib settings` 與瀏覽器測試通過，設定模式 mock 顯示原因。[after: 3.2]

## 4. 行事曆

- [x] 4.1 實作「Month calendar」：待辦色條依 `console.md` 狀態表，逾期紅色，排程 `◷ 時間 標題`，每格超過上限顯示「還有 N 項」，圖例含 ○ ◐ ✓ 逾期 ◷。驗證：`scripts/test-control-panel.cjs` 改寫行事曆案例，斷言四種樣式與圖例。[after: 3.3]
- [x] 4.2 實作「Todo status controls」：右欄日明細的狀態按鈕循環 `open → doing → done → open`，頁內 Enter 新增，沒有日期的待辦清單，點排程開既有抽屜。驗證：`scripts/test-control-panel.cjs` 涵蓋循環、失敗保留原狀態、抽屜開啟。[after: 4.1]
- [x] 4.3 完成「Add todo from the page」：刪除 `#add-todo-action`、`#overview-add-todo`、`#calendar-add-todo` 與相關程式，頁面操作列在這兩頁不再顯示。驗證：全部測試通過，`grep -rn "add-todo-action\|overview-add-todo\|calendar-add-todo" src scripts` 無結果。[after: 4.2]

## 5. 文件與驗收

- [x] 5.1 更新 `docs/design/frontend.md` 的 planning 檔案清單與 `docs/design/implementation-gap.md` 的總覽、待辦狀態項目。驗證：內容審閱，文件列出的檔案都存在。[after: 4.3]
- [x] 5.2 跑完整檢查。驗證：`cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`（無新增警告）、`node scripts/test-control-panel.cjs` 全數通過。[after: 5.1]
- [x] 5.3 真實後端驗收。停止 telebrain 後備份 `telebrain.db`、`-wal`、`-shm` 到 repo 外的資料夾並回報路徑（內含 token，不得進 git，不得讀取內容），以 psmux 路徑重啟，確認 `/api/todos` 待辦筆數與重建前一致，且 1440／1024／390 對照設計稿無水平溢出、無 console 錯誤；測試時不修改使用者的真實待辦，需要時新增測試待辦並於驗收後取消。驗證：附筆數、API 回應與截圖路徑。[after: 5.2]
