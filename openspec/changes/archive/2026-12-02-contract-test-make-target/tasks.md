## 1. 實作

- [x] 1.1 落實 Requirement「make contract-test builds and runs the suite」：`Makefile` 拿掉 target-specific `export GOWORK := off`，改成只在測試那一行設定（需在 make 於 Windows 使用的 shell 下可用；若用 `export` 寫法，確認不會傳到前置目標）；`TELEBRAIN_BIN` 照舊。驗證：在 repo 根目錄實際執行 `make contract-test`，build 成功且契約測試全綠；`make build` 行為不變。
  - spectra-exclude: contract-tests / One command runs the suite | Makefile 流程，沒有可掛的自動化測試；以實際執行 `make contract-test` 驗證

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make contract-test` 通過。
