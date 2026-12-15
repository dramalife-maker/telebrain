# test-views 待辦畫面偶發失敗（重繪時序）

- 狀態：已解決（main 6788338，封存 485c569）。右鍵選單：產品修正，重繪後保住焦點。dialog 版面：測試等待條件的問題，沒有類型時多出的連結會讓 dialog 長高 10px。
- 未處理（之後再看）：行事曆的排程列沒有 id，重繪後焦點仍會掉；焦點跟到「已完成」清單的那條路徑還沒有測試。
- 症狀：
  - 「todo context menu covers status…」偶發 TimeoutError（setup-wizard-inbox-step 驗收期間）。
  - 「todo editor dialog style」偶發一次：開始日期與時間不同列（528≠538），單獨跑都會過（setup-wizard-skeleton 期間）。
- 相關：兩者都發生在 todos 畫面重繪附近，不一定是同一個原因。

## 第 1 輪

- 決定性重現（五號，暫存副本）：扣住改類型的 PATCH 回應，等標題取得焦點後再放行。PATCH 回應觸發清單重繪，焦點跟著消失，Shift+F10 開不出右鍵選單，測試穩定逾時。
- 判斷：這是產品行為，不是測試的問題。用鍵盤操作的使用者會在重繪後失去焦點。
- 改動：重繪時保留原本有焦點的元素（以待辦 id 加上欄位定位）。dialog style 那條另外找決定性重現。
- 預期：扣住 PATCH 的情境修正前必紅、修正後必綠。
- 實際：
  - 做法：`views/js/planning/todos.js` 的 `keepTodoRowFocus`，由 `renderOverviewTodos`、`renderCalendarDetails` 在清列之前呼叫。清單容器加 `tabindex="-1"`。逾期欄隱藏時原本不清列，舊列留在 DOM 裡，改成每次都清。
  - 紅（修正前）：四個新情境全部失敗，實際焦點都是 `BODY`：改類型回應晚到、即時事件重繪後的各列控制項、焦點待辦被移除、逾期欄整欄收起。
  - 綠（修正後）：四個情境全部通過。
  - 防護：九個改壞版本（拿掉還原、拿掉退路、拿掉容器 `tabindex`、不清逾期欄等）各自讓對應情境失敗。
  - 範圍外：行事曆的排程列（沒有待辦 id）重繪後仍會失去焦點。

## dialog style 偶發（528≠538）

- 決定性重現（暫存副本）：扣住 `/api/todo-types` 回應，在量開始日期與量開始時間之間放行，得到 528 與 538。
- 原因：沒有類型時，類型清單回來後多出「設定待辦類型」連結，置中的 dialog 長高，連結下方的欄位下移 10px。舊測試分兩次量位置。兩個欄位一直在同一列，屬於測試等待條件的問題。
- 改動：測試扣住類型回應，dialog 開啟後放行，等連結出現才量位置。產品程式不改。
- 紅：舊的量測順序在上述注入下失敗（`actual: 528, expected: 538`）。綠：新的順序通過。

## quick add 提示文字偶發空字串（2026-12-13，c74ba549）

- 症狀：「quick add form: layout, defaults and every field is posted」偶發失敗，toast 文字 actual 為空字串（pm2 驗收 external-ai-lockdown 時遇到）。
- 原因：`todos.js` 先 `closeQuickAdd`、await 重讀清單、最後才 `showTodoToast`（fdeb3d21 起）；測試在卡片隱藏後就斷言 toast。屬測試等待條件的問題。
- 改動：只改測試，斷言前等 toast 出現文字。
- 紅綠：讓 `GET /api/todos/301` 固定延遲 500ms，舊寫法必敗、新寫法通過。
- 同檔另兩處（存 memo、採用提議）查過，toast 與被等的條件在同一段同步程式，不會競爭，未改。
