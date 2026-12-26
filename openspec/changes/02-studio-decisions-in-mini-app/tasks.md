## 1. 讀與回答

- [x] 1.2 以 `asked` 事件編號讀在等的決定與回答：repository 列出、讀一項、在同一個交易核對編號再存答案；重啟後接續的任務沿用原編號；答過、換成新問題、任務已結束都回可辨認的錯誤。驗證：`database/repository/studio_task_test.go`，含兩個答案同時送、只有一個成功的案例。
- [x] 1.3 [after: 1.2] `GET /api/studio-decisions`、`GET /api/studio-decisions/{id}`、`POST /api/studio-decisions/{id}/answer`：選項與自己寫各走控制台現有的回答流程；400、404、409 照規格。落實「Studio decisions are listed and answered by question」。驗證：`controllers/studio/controller_test.go`、`routers/studio_routes_test.go`、`services/studio` 測試檢查 worker 與 PM 收到的內容跟控制台回答時相同。
- [x] 1.4 [after: 1.3] Mini App 監聽多開這三條，其他工作室路由照舊不存在。落實「Mini App serves studio decisions」。驗證：`routers/miniapp_test.go` 的白名單比對與兩個情境。

## 2. 通知

- [x] 2.1 [after: 1.2] migration 建表 `studio_decision_notice`（最多一列），先派 dev:dba 審；repository 讀、寫、刪。`InlineKeyboardButton` 加 `web_app`，跟 `callback_data` 二選一。驗證：migration 在暫存資料庫跑兩次、第二列被擋；`services/telegram/inline_test.go` 檢查請求內容。
- [x] 2.2 [after: 2.1] 對齊通知的函式：算出內文與按鈕、送新的、改同一則、收掉、改不到時不響地重送、提醒時段以外不響、失敗由下一次定時檢查補；問題出現與被回答，任務停止、刪除、接續、結束，以及啟動時都觸發。落實「One Telegram notice for the waiting studio decisions」。驗證：`services/studio` 用假 bot 的測試涵蓋規格八個情境，並檢查十個同時觸發只送出一則。
- [x] 2.3 [after: 2.2] 工作室的問題不再送協調者：`asked` 事件不標 `notify`，舊的未送通知不送；拿掉 `askedNotice` 與 `QuestionDelivered`；主場的話一律不回答問題；`studio_send` 的說明叫協調者請擁有者按通知的按鈕。落實「Studio questions go to the owner without the coordinator」、移除「Questions on handed-over tasks reach the coordinator」，以及修改後的「PM opens tasks」「PM reports each task to the coordinator」「Studio notices reach the owner」。驗證：改寫 `services/studio/coordinator_test.go`、`database/repository/studio_handover_test.go` 裡問題送協調者的案例；`services/mcp/studio_coordinator_test.go` 檢查說明文字。

## 3. Mini App

- [x] 3.1 [after: 1.4] 工作室分頁：清單、數量、詳情、選項要按 `送出決定` 才送、自己寫與選項互斥、已處理過的提示、失敗時保留內容。落實「Mini App studio tab」。驗證：`scripts/test-mini.cjs` 涵蓋四個情境，淺色與深色各一次。
- [x] 3.2 [after: 3.1] 啟動時讀網址的 `open`，打開清單或那一項，返回鍵回到清單，認不得的值照預設頁；位置寫進 hash。落實修改後的「Mini App navigation and refresh」。驗證：`scripts/test-mini.cjs` 的網址同時帶 Telegram 的登入 hash 與 `open`。

## 4. 整體驗證與文件

- [x] 4.1 [after: 2.3, 3.2] 契約測試（假 agent）：worker 問問題 → 「工作室回報」有一則通知 → 第二題改同一則 → 經 `/mini/api` 回答第一題 → worker 接著做、通知變一項 → 控制台回答第二題 → 通知收掉。改寫 `contract-tests/studio_coordinator_test.go` 裡主場打字回答的段落。
- [x] 4.2 [after: 4.1] `docs/subsystems/studios.md`、`telegram.md`、`brain.md`、`docs/design/frontend.md`；`CHANGELOG.md` 的 `[Unreleased]` 寫明主場打字不再算回答，要到 Mini App 或控制台。驗證：`go test .`。
- [ ] 4.3 [after: 4.2] `make test`、`make linter`、`make linter-new`、`make wire` 通過；`node scripts/test-mini.cjs` 與契約測試在擁有者的 Windows 通過。
- [ ] 4.4 [after: 4.3] 擁有者在手機上實際試：一件任務問問題，從通知按鈕打開那一項並回答；兩件同時問，確認第二件不響、按鈕打開清單。
- [ ] 4.5 [after: 01-telegram-home-topics, 4.4] 封存前：確認 `01-telegram-home-topics` 已封存，`openspec/specs/telegram-home-topics/spec.md` 在 `main` 上，而且本變更 MODIFIED 與 REMOVED 的需求名稱跟 `openspec/specs/studios/spec.md`、`mini-app-ui/spec.md` 現在的一致。驗證：`spectra validate 02-studio-decisions-in-mini-app` 通過。（原 1.1；兩個變更疊著開 PR，所以移到最後。）
