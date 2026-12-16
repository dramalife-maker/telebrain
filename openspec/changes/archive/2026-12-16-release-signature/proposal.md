## Why

自動更新只拿同一個 release 裡的 `checksums.txt` 比對 SHA256。GitHub 帳號或 token 被盜時，執行檔和 checksum 可以一起換掉，更新照樣會裝上去。

## What Changes

- 程式裡釘住一把 ed25519 發布公鑰（`services/desktop/selfupdate/release_key.go`）。有公鑰的版本只接受執行檔帶著 `<執行檔>.sig`、而且簽章對的發布；簽章簽的是該執行檔在 `checksums.txt` 的那一行（SHA256 加檔名），所以舊版的簽章不能拿來冒充新版。
- 沒有簽章或簽章不對時拒絕更新，錯誤碼 `signature_invalid`。
- 公鑰空白的版本照舊只驗 SHA256；之前裝的版本不認得 `.sig`，所以第一個釘住公鑰的版本仍能從舊版更新上去。
- 新增 `telebrain release keygen <私鑰檔>`（產生金鑰、印出公鑰）與 `telebrain release sign --key <私鑰檔> <檔案>...`（寫出 `.sig`；私鑰和程式釘住的公鑰不同時拒簽）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `desktop-self-update`: 發布要帶發布金鑰的簽章。

## Impact

- 程式：`services/desktop/selfupdate`、`cmd/release`、`main.go`。
- 發布流程：每次發布多上傳 `telebrain-desktop-v<版號>-windows-amd64.exe.sig`。
- 釘住公鑰之前要先在發布用的電腦產生金鑰，私鑰不進 repo。
