## 1. 收件匣待辦標成不可信

- [x] 1.1 落實「Todos made from inbox messages are untrusted to every reader」：清單行、確認卡、`mytodo_get` 內文。驗證：`Test_TodoTools_LabelsTheTodosMadeFromInboxMessages_Table`、`Test_TodoTools_MarksTheCardsOfTodosMadeFromInboxMessages`、`Test_TodoTools_GivesInboxTodosToOutsideClients`。

## 2. 文件與整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話。
- [ ] 2.2 [after: 2.1] `make test`、`make linter`、契約測試（`GOWORK=off`）在擁有者機器上全綠。
