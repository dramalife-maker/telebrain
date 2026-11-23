## 1. 實作

- [x] 1.0 落實 Requirement「Readers wait for in-flight advice delivery」（問題紀錄 `.claude/docs/problems/go-advice-send-then-record.md`，同類第二次）：盤點所有讀取剛送出建議的路徑（`GET /api/inbox`、按鈕回呼、回覆目標解析，以及其他以 sent 狀態查詢的地方），全部先呼叫 `AdviceRunner.AwaitDelivery`；在回報列出盤點清單。驗證：決定性測試（假 Telegram 讓送出後卡在記錄前）分別讀清單與觸發按鈕回呼，必須等記錄完成才回應且看得到該建議；變異檢查：拿掉其中一處 AwaitDelivery 時對應測試必紅；`Test_Inbox_Advice_OperatorReplyResolves` 維持綠。
- [x] 1.1 確認 go-rewrite 已 merge main（含第十一批 d400605）。落實 Requirement「Console API parity」的月曆部分：對照 Rust 版 `get_calendar` 與 `openspec/specs/daily-planning`「Calendar API」，實作 `/api/calendar`（待辦、排程展開、筆數上限、週間排程略過週末），時間以可注入時鐘與設定時區計算。驗證：月曆展開的 table-driven 單元測試（含跨月、週末）；兩個 Calendar 契約測試對 Go 執行檔通過。
- [x] 1.2 落實同一 Requirement 的其餘路由：`/api/changelog`、`/api/models`、`/api/models/toggle`、`/api/brain`、`/settings/api/check-port`，對照 Rust 對應 handler 與 `openspec/specs/{console-changelog,profile-model-catalog,brain-briefing-settings}`。驗證：controller 測試；四個對應契約測試對 Go 執行檔通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 匯出後以 go.work 建置成功（只有跑契約測試時設 `GOWORK=off`）；契約測試第一到十一批中 Go 已實作的部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
