## 1. 程式

- [x] 1.1 「Studio notices reach the owner」：PM 只說話、沒開任務也沒轉話的轉交通知一定告訴擁有者，提示詞要協調者寫出答案、不提供 `NOTHING_TO_TELL`；開任務或轉話又說話的提示詞把「PM 已經回答擁有者問的事」算進要說的。驗證：`domain/studio` 的 `Test_QuietOf`、`services/brain` 的 `Test_DeliverStudio_QuietHandoverNotices`、契約測試 `Test_Studios_AnswerOfThePMReachesTheOwner`。
- [x] 1.2 [after: 1.1] 「PM's handling of a handover goes back to the coordinator」：`studio_say` 的 `handover_id`，在之後的回合回答時立刻寫一則 `handover` 事件；不認得的編號拒絕；沒帶編號時回覆說主場收不到。驗證：`services/studio` 的 `Test_Coordinator_AnswerInALaterTurnGoesBack`、`services/mcp` 的 `Test_Studio_ToolsPassTheArgumentsOn`。
- [x] 1.3 [after: 1.2] `docs/subsystems/studios.md` 與 `CHANGELOG.md`。驗證：`go test .`。

## 2. 擁有者

- [x] 2.1 [after: 1.3] `spectra validate handover-answer-reaches-owner` 通過（雲端沒有 spectra CLI）。
- [x] 2.2 [after: 1.3] 擁有者實際試：請協調者叫工作室查一件小事再回報，答案出現在 Telegram 的「工作室回報」；再請它開一件任務，「開了」這句不會送來。
