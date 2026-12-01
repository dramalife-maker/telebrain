## 1. 修正

- [x] 1.1 落實 Requirement「Group re-evaluation identifies triggers unambiguously」的 log 部分：`services/inbox/advice_reeval.go` 的群組解析失敗路徑記下模型原始輸出（先過 untrusted-field sanitizer，再截到最多 2000 字），連同 member ids 與 trigger ids 一起記。驗證：單元測試斷言 log 含截斷過的輸出、超長輸出被截斷，而且不會帶出結束標籤。
- [x] 1.2 找出原因：用 `BuildGroupReevalInput` 產生的實際 prompt 格式，搭配假 analyzer 重現可疑的輸出形態，例如鍵名用 `id`／`ID`、數字包成字串、把 outbound id 放進 assignments，判斷哪一種會得到 `assignment.message_id 必須是整數`。若需要正式環境的原始輸出才能確認，先完成 1.1 並回報 pm1，由 pm1 安排部署後收集。
- [x] 1.3 [after: 1.2] 修正：`formatGroupTriggerLine` 的標示改成與輸出 schema 相同的鍵名（例如 `message_id: 123`），指示中明說只指派 inbound；若 1.2 證實模型會把數字包成字串，評估在不放寬未知 id 與非成員檢查的前提下接受純數字字串。驗證：以觀察到的輸出格式做 fixture，修正前解析失敗、修正後成功；既有的拒絕案例（未知 id、重複、非成員、小數）維持失敗。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.3] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 上線確認

- [x] 3.1 [after: 2.1] 重啟後觀察正式 log 一段時間，確認 `inbox advice group re-evaluation failed` 不再反覆出現；若仍出現，依 log 記下的原始輸出開下一輪。
