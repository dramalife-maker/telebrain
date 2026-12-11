## 1. 實作

- [x] 1.1 落實「Self-destructing photos are not downloaded」（design「Decisions」）。驗證：情境「Timed photo is skipped」與一般照片照常下載的單元測試。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Changed 一句白話（對方設了限時的照片不再下載保存）。