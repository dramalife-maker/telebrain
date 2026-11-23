<tl;dr>
**何時要想起這則：** 驗收 Go 版的安全修補（防跳脫、權限閘門），或從 `git archive HEAD` 乾淨建置 go-rewrite。
**不要做：**
- 只看「測試先紅後綠」的回報就接受安全測試。
- 在乾淨匯出的 go-rewrite 目錄設 `GOWORK=off` 建置主模組。
- 在測試資料裡用參考專案的名稱當假專案名。
**要做：**
- 暫時讓防護函式直接回傳原值（例如讓 `sanitizeUntrustedField` 不做事），確認對應的測試會失敗，再還原。
- `GOWORK=off` 只用在 `contract-tests/`；主模組要靠 `go.work` 找到 `pkg/` 模組。
- 驗收時 grep 新增檔案（含測試）是否出現參考專案的名稱。
**意圖：** 安全測試必須真的擋得住退步；commit 內容必須能從乾淨目錄建置。
</tl;dr>

## 使用者為何希望這樣改（意圖）

Go 版是從 Rust 搬過來的；Rust 修過的安全問題若在 Go 退步，只有測試能擋。測試若在拿掉防護後仍然通過，等於沒有防護。

## 問題描述

- go-inbox-advice 驗收後，安全審查發現分析與單則再評估的 prompt 沒有去掉 `<` `>`（Rust ddc76f7 已修）。go-inbox-advice-thread 補上共用 sanitize 與三個「結束標籤不出現」測試。
- pm2 在乾淨匯出目錄沿用契約測試的 `GOWORK=off`，建置失敗，錯誤是 `package pkg/migration is not in std`。
- 新測試用參考專案的名稱當假專案名，違反 repo 不出現參考專案名稱的規則。

## 解決方法

- 暫時讓 `sanitizeUntrustedField` 直接回傳輸入，三個新測試都失敗；還原後全綠。
- 乾淨匯出目錄不設 `GOWORK`，build 與 vet 通過。
- 假專案名改成 `alpha`（go-rewrite 7cfb1ac）。

## 避免方法

- 驗收安全修補時，固定把防護函式暫時改成直接回傳原值並跑一次測試。
- 乾淨建置的指令與契約測試的指令分開寫，不共用環境變數。

## 相關檔案

- go-rewrite：`domain/inbox/advice_analysis.go`、`domain/inbox/advice_sanitize_test.go`、`domain/agent/gate.go`
