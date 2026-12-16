## 1. 提示結構

- [x] 1.1 落實「Initial analysis prompt layout」：`advicePromptHead` 分成六段、補三個範例、改成各欄位長度、寫明 skip 與 duplicate 的 kind。驗證：`Test_BuildAdvicePrompt_FixedText` 檢查各段順序與固定文字，`Test_BuildAdvicePrompt_ExamplesAreValid` 把每個範例交給 `ParseAndValidateAdvice`。

## 2. 文件與驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` `[Unreleased]` 一句白話。
- [x] 2.2 [after: 2.1] `go test ./domain/inbox/ ./services/inbox/` 全綠。
- [x] 2.3 [after: 2.2] 擁有者在 Windows 上跑 `make test`、`make linter` 與契約測試。
- [ ] 2.4 [after: 2.3] 擁有者實際使用：fyi 與 action 的判斷比較一致，格式錯誤的分析變少。

## 3. 合併後修正

- [ ] 3.1 落實「A duplicate id written as text is read」：只含數字的字串當成編號，其他字串照舊報錯。驗證：規格表格每一列的單元測試。
- [ ] 3.2 提示要求 `duplicate_of` 寫成不加引號的整數（schema 與欄位規則各一處）。驗證：`Test_BuildAdvicePrompt_FixedText`。
- [ ] 3.3 修正範例：fyi 的「下週一」改成「1/5」；action 的 facts 改成訊息裡有的事。驗證：`Test_BuildAdvicePrompt_ExamplesAreValid` 加上範例不含相對日期的檢查；facts 是否都在對話裡由人看。
- [ ] 3.4 [after: 3.1, 3.2, 3.3] `make test`、`make linter` 全綠。
