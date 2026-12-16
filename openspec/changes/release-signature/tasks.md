## 1. 實作

- [x] 1.1 檢查時下載並驗證執行檔的 `.sig`，錯誤碼 `signature_invalid`
- [x] 1.2 `telebrain release keygen` 與 `telebrain release sign`
- [x] 1.3 在發布用的電腦產生金鑰，把公鑰填進 `release_key.go`
- [x] 1.4 發布流程加上 `release sign` 與上傳 `.sig`

## 2. 驗證

- [x] 2.1 Go 單元測試
- [x] 2.2 用 `-tags updatetest` 的端到端更新驗證（帶 `.sig`）

## 3. 合併後補強

- [x] 3.1 落實「The published build always wants the release key」：一般建置的預設來源帶釘住的公鑰、公鑰不空白、不讀測試變數。驗證：一般建置的測試；`DefaultSource` 不帶 `PublicKey`、`releasePublicKey` 改空字串兩個變異都轉紅。
- [x] 3.2 [after: 3.1] `updatetest` 建置可用 `TELEBRAIN_UPDATE_TEST_KEY` 換公鑰（只在假 API 為 loopback 時），檢查更新與 `release sign` 都用它；格式錯誤要報錯。驗證：`go test -tags updatetest` 的表格測試（loopback、沒設假 API、沒設測試金鑰、格式錯誤）。
- [x] 3.3 [after: 3.2] `CHANGELOG.md` 那行改成已生效的說法；`AGENTS.md` 自動更新段落補測試金鑰；`.claude/docs/learning-notes/2026-12-04/self-update-e2e-check.md` 補用測試金鑰簽章的步驟。
- [x] 3.4 [after: 3.3] `make test`、`make linter`、`go test -tags updatetest ./services/desktop/selfupdate/ ./cmd/release/` 全綠。
