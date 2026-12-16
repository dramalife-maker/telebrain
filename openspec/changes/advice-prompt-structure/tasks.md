## 1. 提示結構

- [x] 1.1 落實「Initial analysis prompt layout」：`advicePromptHead` 分成六段、補三個範例、改成各欄位長度、寫明 skip 與 duplicate 的 kind。驗證：`Test_BuildAdvicePrompt_FixedText` 檢查各段順序與固定文字，`Test_BuildAdvicePrompt_ExamplesAreValid` 把每個範例交給 `ParseAndValidateAdvice`。

## 2. 文件與驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` `[Unreleased]` 一句白話。
- [x] 2.2 [after: 2.1] `go test ./domain/inbox/ ./services/inbox/` 全綠。
- [ ] 2.3 [after: 2.2] 擁有者在 Windows 上跑 `make test`、`make linter` 與契約測試。
- [ ] 2.4 [after: 2.3] 擁有者實際使用：fyi 與 action 的判斷比較一致，格式錯誤的分析變少。
