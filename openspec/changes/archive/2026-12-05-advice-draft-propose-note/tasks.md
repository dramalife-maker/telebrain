## 1. 修正

- [x] 1.1 落實 `inbox-advice-thread`「Discussion note explains how to propose a draft」：`domain/inbox/advice_discussion.go` 的 `DiscussionNote` 結尾規則加入 `inbox_advice_propose` 的使用時機、不得未成功就宣稱已更新、成功後提示可在控制台「採用新草稿」。驗證：先寫失敗的單元測試斷言說明包含 `inbox_advice_propose`、建議編號與「不得宣稱」規則，再修正；契約測試（`GOWORK=off`）若有斷言說明全文則同步更新並全綠。
- [x] 1.2 [after: 1.1] `CHANGELOG.md` Unreleased 一句白話；`make build`、`make test`、`make linter` 通過。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.2] 擁有者在某則建議的討論說「更新草稿」，控制台出現「採用新草稿／保留原本」，採用後草稿更新。（擁有者已驗收 2026-12-05）

