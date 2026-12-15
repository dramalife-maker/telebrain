## 1. 實作

- [x] 1.1 檢查時下載並驗證執行檔的 `.sig`，錯誤碼 `signature_invalid`
- [x] 1.2 `telebrain release keygen` 與 `telebrain release sign`
- [ ] 1.3 在發布用的電腦產生金鑰，把公鑰填進 `release_key.go`
- [ ] 1.4 發布流程加上 `release sign` 與上傳 `.sig`

## 2. 驗證

- [x] 2.1 Go 單元測試
- [ ] 2.2 用 `-tags updatetest` 的端到端更新驗證（帶 `.sig`）
