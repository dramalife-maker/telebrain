<tl;dr>
**何時要想起這則：** 處理外部 PR 合併，或作者的環境跑不了完整驗收（契約測試、test-views、test-mini、`make linter`）時。
**不要做：**
- 因為作者環境跑不了某些項目就略過該項目。
- 只看作者跑過的 Go 套件測試結果就合併。
- 合併後才拉下來，不確認 HEAD tree 與驗收時測過的 tree 相同。
**要做：**
- 用 `git merge-tree --write-tree main <PR 分支>` 算出「main 合併 PR 後」的 tree，從該 tree 的乾淨副本補跑全套驗收（linter、`make test`、契約、test-views、test-mini），並做一次變異。
- 合併前再算一次 merge-tree，確認結果與驗收時相同。
- 合併後 pull 下來的 HEAD tree 必須等於驗收過的 tree。
**意圖：** 外部貢獻與內部程式走同一套驗收才上正式環境，不因作者環境限制而降低標準。
**自問：** 合併後要上線的 tree 是我實際測過的那個嗎？
</tl;dr>

## 使用者為何希望這樣改（意圖）

外部貢獻也要經過同一套驗收才能上正式環境。作者環境跑不了契約測試、test-views、test-mini、`make linter`，這不是略過驗收的理由，驗收者要自己補跑。

## 問題描述

外部 PR 作者的環境無法跑契約測試、test-views、test-mini、`make linter`，作者只跑了部分 Go 套件。

## 原因

驗收覆蓋依賴作者的環境，而作者的環境缺少部分工具與資料，因此測試結果不完整。另外，PR 分支本身通過測試，不代表合併進 main 後的 tree 通過測試；驗收必須針對合併後的 tree。

## 解法

1. 用 `git merge-tree --write-tree main <PR 分支>` 算出合併後的 tree。
2. 從該 tree 匯出乾淨副本，補跑全套：`make linter`、`make test`、契約測試、test-views、test-mini。
3. 做一次變異，確認測試會失敗。
4. 合併前再算一次 merge-tree，與步驟 1 的結果比對，不同就重新驗收。
5. 合併後，pull 下來的 HEAD tree 必須等於步驟 1 的 tree。

## 避免方法

- 驗收對象是「合併後的 tree」，用 tree hash 比對，不只比對 commit 或分支。
- 作者環境無法跑的項目，由驗收者補跑，不因此跳過。

## 相關檔案

- 外部 PR 合併流程（無程式檔案）
