## 1. 實作

- [x] 1.1 落實 MODIFIED「Startup hello includes salutation only when set」：`greet()` 改用 `GetBrainInfo` 的判斷（session 優先，再用設定）取得 agent 和模型，再用設定查 agent 的 Provider 名稱，依規格組字串。可以把組字串抽成一個純函式，方便測試。`/api/brain` 的回應不變。驗證：單元測試涵蓋規格四個情境，以及 Provider 找不到、agent 不在設定裡；預期轉綠：session 釘住的 agent 跟設定不同時，訊息寫的是 session 的 agent。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter`、`make wire` 通過；`make contract-test` 全綠（有斷言啟動訊息的契約測試照新格式更新，不放寬）；`spectra validate startup-hello-brain-info`。
