## 1. 排程與待辦 API

- [x] 1.1 在 `src/schedules.rs` 新增逐日展開函式，實作設計決策「重複排程每日只算第一次」：給定排程、時區與日期範圍，回傳每個實際執行日與當日第一次本地時間，不含現在之前的觸發。驗證：`cargo test --lib schedules::` 新增平日 cron、每分鐘 cron（42 天內最多 42 筆）、單次排程、跨時區測試。
- [x] 1.2 實作 Todo list API（設計決策：日期分組由伺服器計算；無法解析的 due_at 視為未排日期）：`GET /api/todos` 回 `today`、`timezone`、`external_destination`、`truncated` 與解析後日期。驗證：`src/settings/tests.rs` 新增合法格式、`next Friday`、時區換日、外部目的地、無 store 回 503 的測試。
- [x] 1.3 實作 Todo write API：`POST /api/todos` 與 `PATCH /api/todos/{id}` 回傳規格內狀態碼，重複設定相同狀態回 200。驗證：`src/settings/tests.rs` 涵蓋 201、400（空白、不存在日期）、404、503。[after: 1.2]
- [x] 1.4 實作 Calendar API（設計決策：無法計算的排程不中斷月曆；月曆只顯示未完成待辦）：`GET /api/calendar` 合併 open 待辦與 active 排程，範圍超過 42 天回 400，壞 cron 計入 `skipped_schedules`。驗證：`src/settings/tests.rs` 涵蓋 42／43 天邊界、from 晚於 to、壞 cron、已完成待辦不出現。[after: 1.1, 1.2]
- [x] 1.5 實作 Active agent work API：`GET /api/followups` 只回 active，`next_run` 轉成 `scheduler.timezone` 本地時間。驗證：`src/settings/tests.rs` 新增 active 與 done 混合、時區轉換測試。

## 2. 總覽

- [x] 2.1 實作 Today list on Overview（設計決策：復原留在列內；資料在進入頁面與操作後更新）：總覽顯示逾期、今天、未排日期（預設收合），列上可完成、取消、復原，外部目的地有提示，無項目有訊息。驗證：瀏覽器以真實後端新增三種日期的待辦確認分組，操作失敗時用攔截請求確認列狀態不變。[after: 1.3]
- [x] 2.2 實作 Add todo from the page（設計決策：新增待辦共用一個表單）：總覽與行事曆頂部列顯示「新增待辦」，按下後焦點進表單，日期預設選定日，失敗時輸入保留。驗證：瀏覽器確認成功與失敗流程，其他工具的頂部列不出現此按鈕。[after: 2.1]
- [x] 2.3 實作 Active agent work on Overview：總覽唯讀顯示標題、下次時間、嘗試次數，無資料時有訊息。驗證：瀏覽器確認有資料與空狀態，該區塊沒有操作按鈕。[after: 1.5, 2.1]

## 3. 行事曆

- [x] 3.1 實作 Month calendar 的共用月曆與總覽迷你月曆（設計決策：月曆週起始為週日）：六週七欄，標示今天、待辦與排程，點日期後清單切到該日並可回今天。驗證：瀏覽器切換日期確認清單內容，跨月日期也可選。[after: 1.4, 2.1]
- [x] 3.2 依 App-level tools 新增行事曆工具，導覽順序為總覽、行事曆、排程、資料、設定：完整月份、上下月、回今天、日明細、無日期待辦，點排程開啟既有抽屜，`skipped_schedules` 大於 0 時顯示提示。驗證：開啟 `/?view=calendar` 確認，`src/settings/tests.rs` 更新導覽順序斷言，鍵盤可操作月曆與抽屜。[after: 3.1]
- [x] 3.3 調整窄視窗版面：390px 時月曆、日明細與新增待辦可及，無文件層級水平溢位，日期格點擊範圍至少 44px 高。驗證：瀏覽器在 1440、1024、390px 截圖並以 evaluate_script 量測溢位與格高。[after: 3.2]

## 4. 收尾

- [x] 4.1 完整驗收：`cargo test --lib`、`cargo fmt --check` 通過；重啟 telebrain 後確認 Telegram 建立的待辦在網頁重新整理後出現、網頁完成的待辦在 `mytodo_list` 顯示完成；測試資料事後取消；執行 impeccable detect 於 `src/settings/page.html` 並處理發現。[after: 2.2, 2.3, 3.3]

## 5. 版面改善

- [x] 5.1 實作「月曆與今日清單左右並排」：總覽及行事曆桌面左側大月曆、右側獨立捲動明細，總覽狀態縮為摘要，窄視窗上下排列；驗證瀏覽器 1440、1024、390px、矮視窗與長清單的相對位置、月曆格高與溢位。
- [x] 5.2 調整 Add todo from the page：表單按需展開、聚焦與關閉保留草稿；行事曆未排日期預設收合且顯示筆數；驗證選定日期新增、成功、失敗輸入保留及鍵盤操作。[after: 5.1]
- [x] 5.3 驗收版面：執行控制台瀏覽器測試、`cargo test --lib settings::`、`cargo fmt --check`、impeccable detect 與 Spectra validate，記錄截圖及驗證結果。[after: 5.2]
