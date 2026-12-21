## 1. 通知送到主場

- [x] 1.1 `drainStudios` 取通知回合的回覆（`send_message` 優先，其次串流文字）並用 `Messenger.Send` 送到主場，成功後才 `Mark`；沒說話時送固定一行。`silentTurn` 的其他呼叫者行為不變。驗證：brain 測試用假 Messenger，涵蓋 Requirement「Studio notices reach the owner」的五個 Scenario，另驗證回合失敗時不送也不 Mark、通知回合仍不能 `studio_send`。
- [x] 1.2 送失敗的文字留在記憶體，下次交付以純文字重送，不重跑回合，後面的通知排在它後面。驗證：假 Messenger 注入一次錯誤，斷言模型回合數 1、訊息 1 則、Mark 在成功之後。
- [x] 1.4 轉交通知的安靜規則：PM 只開任務或轉話且沒說話、沒出錯時一律不送；PM 有說話時提示詞要求沒有要問擁有者就回 `NOTHING_TO_TELL`，回它或空白就不送；出錯照常送。不送的通知回合成功後就 `Mark`。驗證：四個對應 Scenario 的 brain 測試與 `NoticePrompt` 測試。
- [x] 1.3 通知提示詞說明：這個回合寫的文字會直接送到主場給擁有者。驗證：`NoticePrompt` 各種類的測試。

## 2. 完成未看

- [x] 2.1 repository：查未讀（report 事件 `read_at IS NULL`）的任務與工作室計數，和標為已讀（只改 `read_at IS NULL` 的列，回傳是否有改）。不加 migration；計數以一次查詢取回所有工作室。驗證：暫存資料庫測試，含重複標記時間不變。
- [x] 2.2 API：工作室加 `unread`（數字）、任務與卡片加 `unread`（布林）；`POST /api/studio-tasks/{id}/read` 標已讀，有改才發 `studios` 事件；不存在的任務 404。驗證：controller 測試，含 GET 不改已讀狀態。
- [x] 2.3 控制台：清單、任務面板、收合的「已完成」群組、對話卡片的藍色圓點；清單不顯示件數文字，只放進 aria-label；任務頁顯示結果且分頁可見時標已讀，分頁由隱藏變可見時也要標。驗證：test-views 涵蓋三個 Scenario、開著任務頁時回報才到、清單收合。

## 4. 上版後追加（2026-12-21）

- [x] 4.1 落實「Owner marks all finished tasks of a studio read」：`POST /api/studios/{id}/read` 一次更新該工作室所有未讀的 report 事件（不加 migration），有改才發一次 `studios` 事件；工作室標題列「更多」選單（`#studio-menu`）加一項，帶圖示，沒有未讀時停用，選了就關選單。驗證：repository 與 controller 測試（其他工作室不受影響、404、重按不發事件）、test-views 兩個 Scenario 與失敗時圓點保留。
- [x] 4.2 寫 `delivered_at` 失敗時保留送出時間，補寫用送出時間、不重送。驗證：注入一次 `Mark` 失敗，斷言訊息 1 則、補寫時間等於送出時間。
- [x] 4.3 [after: 4.2] 更新 `docs/subsystems/studios.md` 與 `CHANGELOG.md` 的 Unreleased。驗證：`make test`、`make linter`、test-views、`Test_Studio` 契約測試通過。

## 5. 工作室頁的操作訊息（2026-12-21）

- [x] 5.1 落實「Studio actions show their result in the studios tool」：工作室頁自己的訊息列取代 `studios.js` 的所有 `showBanner`，4.1 放在 `#studio-compose-error` 的錯誤也改到這裡；欄位驗證與送訊息的錯誤留在原處。驗證：test-views 對每個動作斷言失敗文字真的可見（1440 與 390、任務面板開著時），另含兩個 Scenario。
- [x] 5.2 [after: 5.1] 更新 `CHANGELOG.md` 的 Unreleased 與 `docs/subsystems/studios.md`。驗證：`make test`、`make linter`、test-views 通過。

## 3. 收尾

- [x] 3.1 更新 `docs/subsystems/studios.md` 與 `CHANGELOG.md` 的 Unreleased。驗證：`make test`、`make linter`、`Test_Studio` 契約測試通過。
- [x] 3.2 擁有者實測：任務完成後主場收到協調者訊息，控制台看到未讀圓點，打開後消失。
