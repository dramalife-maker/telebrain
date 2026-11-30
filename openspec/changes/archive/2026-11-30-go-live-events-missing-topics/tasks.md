## 1. 補發布點

- [x] 1.1 落實 Requirement「Every console topic has a publisher」的 `inbox`、`advice-thread`：找出寫入 `inbox_candidates`、`inbox_advice_batches`、`inbox_advice_inputs`、`inbox_advice_messages` 的所有路徑（API command、大腦討論回合記錄回覆、MCP advice 工具、分析／送出／過期／再評估等背景工作），在寫入 commit 後發對應 topic（`inbox_advice_batches` 兩個都發）。發布位置選能涵蓋所有寫入者的那一層，不要只在 controller 發。驗證：單元測試涵蓋「大腦回覆記進討論 → 發 `advice-thread`」「新建議批次存入 → 發 `inbox`」「控制台送出討論訊息 → 發 `advice-thread`」「候選狀態改變 → 發 `inbox`」。
- [x] 1.2 落實同一 Requirement 的 `settings`：`app_settings`、`agents`、`agent_models`、`chat_allowed`、`inbox_whitelist` 的寫入發 `settings`（含設定 API 存檔、登入流程寫入 user-client 欄位）。驗證：單元測試涵蓋設定存檔與 agent 模型更新各發一次。
- [x] 1.3 落實同一 Requirement 的 `status`、`brain`、`logs`：`services/events` 在至少有一條事件串時每秒比對執行狀態快照、`GET /api/brain` 回應內容、最新 log 檔大小／修改時間，有變化才發；沒有連線時不檢查。時鐘與比對來源可注入，測試用決定性方式觸發，不 sleep 等待。驗證：單元測試涵蓋「有變化才發」「沒有連線時不檢查」「log 追加一行 → 發 `logs`」。
- [x] 1.4 守門測試：`domain/event/event.go` 每個 topic 在非測試程式碼都至少有一個發布點（可用 go/ast 或 grep 方式實作），新增 topic 沒有發布點時測試失敗。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3, 1.4] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 重啟後，擁有者在收件匣討論窗送出訊息，大腦回覆後不用切換建議就出現在討論窗；新的主動建議出現時清單自動更新。
