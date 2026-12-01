## 1. 實作

- [x] 1.1 落實 Requirement「Tray mode opens a maximized window on start」：系統匣模式在服務就緒後自動打開控制台視窗；所有開啟路徑（啟動、系統匣選單、第二次啟動時叫回、設定模式）都以最大化顯示。驗證：單元測試以可注入的視窗介面斷言，啟動完成後有呼叫開啟並最大化，各開啟路徑也都會最大化；並用 `explorer.exe` 啟動暫存快照的系統匣版（不碰正式實例，資料庫用暫存資料夾）確認視窗出現且為最大化。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make build-desktop`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者點兩下啟動，視窗自動打開且為最大化。
