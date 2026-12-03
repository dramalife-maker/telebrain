## 1. 後端

- [x] 1.1 落實 Requirement「Topics of the home group are recorded」：新增記憶體話題紀錄（最多 50 筆、依最後看到時間淘汰、併發安全），在 services/telegram dispatcher 收到 `chat.group_id` 的訊息、且發送者是該聊天允許的使用者時記錄（在話題允許清單過濾之前；話題名稱取自訊息所附話題建立訊息的名稱；不記內容）。驗證：單元測試涵蓋允許清單外的話題被記錄且訊息不被處理、其他聊天不記錄、不允許的使用者不記錄、超過 50 筆淘汰最舊、General 記為 null。
- [x] 1.2 [after: 1.1] 落實 Requirement「Home topic list API」：新增 `GET /settings/api/chat/home-threads`，合併記錄的話題與 sessions 紀錄中家用群組的話題（去重、記錄的在前）；未設定 group_id 回空清單。驗證：controller 測試涵蓋情境「Recorded and session topics」與未設定 group_id；暫存資料庫。

## 2. 控制台

- [x] 2.1 [after: 1.2] 落實 Requirement「Home topic picker dialog」：設定 → 聊天「主場話題 ID」旁加「選擇」按鈕與對話框（單選、每 2 秒重抓保留選擇、提示文字、使用／取消／Escape），新 JS 依 docs/design/frontend.md 規則放置。驗證：`scripts/test-views.cjs` 新增情境——選取偵測到的話題後欄位填入且未存檔、開著時新話題出現且選擇保留、選「不使用話題」清空欄位、目前欄位的話題即使 API 沒回也被列出並選中。

## 3. 文件與整體驗證

- [x] 3.1 [after: 1.2, 2.1] `AGENTS.md` 補話題紀錄與新 API 一句；`CHANGELOG.md` Unreleased 照新寫法一句；`make build`、`make test`、`make linter`、`make wire` 通過，`gofmt -l`、`go vet` 乾淨，`scripts/test-views.cjs` 通過。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 重啟後在家用群組的某個話題傳一則訊息，打開設定 → 聊天 → 選擇，看到該話題並能選取填入。
