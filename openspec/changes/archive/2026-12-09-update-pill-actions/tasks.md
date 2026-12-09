## 1. 實作

- [x] 1.1 落實「Top bar pill acts in place」（design「Decisions」）。驗證：`scripts/test-views.cjs` 涵蓋「Available version downloads in place」「Ready update restarts in place」「Failed download recovers」、下載中點擊不動作、連點只送一次。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話（頂端的新版按鈕按下就直接下載、下載完按下就重新啟動，不再跳到設定頁）；`make build` 與 test-views 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者下次有新版時按膠囊完成下載與重啟，全程不跳頁。