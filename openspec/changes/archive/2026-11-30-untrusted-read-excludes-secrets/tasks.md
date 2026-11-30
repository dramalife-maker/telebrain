## 1. 實作

- [x] 1.1 落實 Requirement「Untrusted turns cannot read secret files」：在不可信回合的讀取閘門（`services/brain/advice.go`，以及其他會在不可信回合放行讀取的地方）加入機密檔規則。比對以正規化、解析過符號連結後的路徑為準，不分大小寫；搜尋類請求如果帶有 glob 或路徑，涵蓋到機密檔就拒絕。驗證：單元測試涵蓋每一種機密檔樣式、`logs` 或 `webview` 路徑段、專案內的一般檔案照常放行、經符號連結指向機密檔要拒絕、大小寫變體要拒絕、一般回合不受影響、拒絕時有寫稽核紀錄。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。
