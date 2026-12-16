## 1. 收件匣待辦標成不可信

- [x] 1.1 落實「Todos made from inbox messages are untrusted to every reader」：清單行、確認卡、`mytodo_get` 內文。驗證：`Test_TodoTools_LabelsTheTodosMadeFromInboxMessages_Table`、`Test_TodoTools_MarksTheCardsOfTodosMadeFromInboxMessages`、`Test_TodoTools_GivesInboxTodosToOutsideClients`。

## 2. 文件與整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話。
- [x] 2.2 [after: 2.1] `make test`、`make linter`、契約測試（`GOWORK=off`）在擁有者機器上全綠。

## 3. 拿掉標題前的來源標記

- [x] 3.1 收件匣待辦的清單行、`mytodo_get` 標題行與確認卡不再加 `[收件匣] `；標題消毒與 `inbox_todo` 區塊照舊，外部 client 待辦的 `[外部:名稱] ` 不變。驗證：`Test_TodoTools_LabelsTheTodosMadeFromInboxMessages_Table`、`Test_TodoTools_MarksTheCardsOfTodosMadeFromInboxMessages` 改成新的預期。
- [x] 3.2 [after: 3.1] `CHANGELOG.md` 那一行拿掉「會標上「[收件匣]」」；`make test`、`make linter` 全綠。
