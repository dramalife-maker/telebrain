## 1. 修正

- [x] 1.1 落實 Requirement「Todo list re-render keeps keyboard focus」：重繪前記下有焦點的待辦 id 和欄位，重繪後還原；那筆待辦不見了，就把焦點移到清單容器。先讀 `.claude/docs/problems/views-todos-rerender-flaky.md`。驗證：在 `scripts/test-views.cjs` 新增決定性情境，扣住改類型的 PATCH 回應，焦點落到標題後再放行，接著 Shift+F10 開出選單。這個情境修正前必紅、修正後必綠；另加「待辦被刪除後焦點落在清單容器」情境。紅綠結果填進問題紀錄。
- [x] 1.2 「todo editor dialog style」偶發：用注入延遲（例如延後字型或樣式表載入、延後 dialog 開啟後的資料填入）找出決定性重現。屬於產品問題就修，屬於測試等待條件的問題就改測試等待條件。驗證：重現情境修正前必紅、修正後必綠；找不到能重現的時序就照實記進問題紀錄並維持觀察中，不得以重跑次數當作證據。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `scripts/test-views.cjs` 全部通過；`make build`、`make test` 通過。
