# test-views 待辦畫面偶發失敗（重繪時序）

- 狀態：修正中（規格 `todos-rerender-keeps-focus`）
- 症狀：
  - 「todo context menu covers status…」偶發 TimeoutError（setup-wizard-inbox-step 驗收期間）。
  - 「todo editor dialog style」偶發一次：開始日期與時間不同列（528≠538），單獨跑都會過（setup-wizard-skeleton 期間）。
- 相關：兩者都發生在 todos 畫面重繪附近，不一定是同一個原因。

## 第 1 輪

- 決定性重現（五號，暫存副本）：扣住改類型的 PATCH 回應，等標題取得焦點後再放行。PATCH 回應觸發清單重繪，焦點跟著消失，Shift+F10 開不出右鍵選單，測試穩定逾時。
- 判斷：這是產品行為，不是測試的問題。用鍵盤操作的使用者會在重繪後失去焦點。
- 改動：重繪時保留原本有焦點的元素（以待辦 id 加上欄位定位）。dialog style 那條另外找決定性重現。
- 預期：扣住 PATCH 的情境修正前必紅、修正後必綠。
- 實際：（待填）
