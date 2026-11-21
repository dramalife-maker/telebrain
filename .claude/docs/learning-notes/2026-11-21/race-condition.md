<tl;dr>
**何時要想起這則：** 前端重繪同一筆資料（例如按鈕切換後呼叫 refresh）、或 Playwright 測試偶發找不到元素時。
**不要做：**
- 不要在 fetch 之前把容器清成「載入中」，重繪同一筆時必須保留既有 DOM。
- 不要放寬測試斷言來掩蓋偶發失敗，先找出時序根因。
**要做：**
- 比對 `currentDetailSchedule.id`：同一筆保留內容，只有切換到不同 id 時才顯示載入中。
- 保留 requestId 機制，防止舊回應覆蓋新畫面。
**意圖：** 不改既有測試斷言，從根因修正前端。
**自問：** 這次重繪是同一筆還是切換到另一筆？fetch 期間目標元素還存在嗎？
</tl;dr>

## 使用者為何希望這樣改（意圖）

使用者要求不修改既有測試斷言，從前端根因修正偶發失敗。

## 問題描述

`src/static/js/schedule/detail.js` 的 `renderScheduleDetail` 每次重繪都先把容器替換為「載入詳情中…」，再發出 fetch。

按下暫停後，`handleTogglePause` 呼叫 `refreshSchedules({ keepSelection: true })` 重繪同一筆。在 fetch 期間 `#schedule-action-pause` 不存在。測試以 `waitForFunction(() => document.getElementById('schedule-action-pause').textContent === '恢復')` 等待，讀到 `null` 而失敗。

失敗率約 2/8。加入連接器精靈後時序改變，失敗才明顯。

## 錯誤原因

重繪路徑無條件清空 DOM。同一筆資料的重新整理與切換到不同筆使用相同的清空邏輯，因此重新整理期間按鈕短暫消失，與測試的讀取時機競爭。

## 解決方法

- 重繪「目前顯示中的同一筆」時保留既有內容。
- 只有切換到不同 id 時才顯示載入中（以 `currentDetailSchedule.id` 比對）。
- requestId 機制保留，防止舊的 fetch 回應覆蓋新畫面。
- 驗證：該測試連跑 20 次全數通過；整套測試跑兩輪全數通過。

commit：`3512842`。

## 避免方法

- 重新整理同一筆資料時，不先清空 DOM。
- 偶發失敗必須找根因，不放寬斷言。
- 驗收時在 HEAD 上以相同次數重跑，確認失敗是否由新變更引起。

## 相關檔案

- `src/static/js/schedule/detail.js`（`renderScheduleDetail`、`handleTogglePause`）
- 使用 `#schedule-action-pause` 的 Playwright 測試

---

<tl;dr>
**何時要想起這則：** 從背景（MCP 工具、通知、排程）對進行中的 agent session 送 prompt 時。
**不要做：**
- 不拿 session 的回合鎖就直接 `session.Prompt`。
- 在 agent 自己的回合內同步呼叫會等回合鎖的方法（會死鎖）。
**要做：**
- 背景 prompt 一律在回合鎖下以「靜默回合」送出：重置串流、結束後丟棄串流文字與該 chat/thread 的 relay。
- 呼叫端用 goroutine 派送，讓工具呼叫立即返回、通知等回合結束再送。
- 測試兩件事：使用者回合中觸發不會混進回覆；回合內觸發不死鎖。
**意圖：** 系統內部的通知不能混進使用者看到的回覆或送到 Telegram。
</tl;dr>

## 使用者為何希望這樣改（意圖）

記憶通知是給大腦的靜默資訊，使用者不應在 Telegram 看到它，也不能打斷或汙染正在進行的回覆。

## 問題描述

go-agent-switch-notify 的記憶通知對進行中的主聊天 session 直接呼叫 `Prompt`，沒拿該 slot 的回合鎖。使用者回合進行中時，通知回合與使用者回合並行，agent 對通知的回應可能串進使用者的串流回覆、送到 Telegram，或讓 relay 錯配。自動安全審查（security-guidance hook）在 commit 後標出。

## 解決方法

抽出 `silentTurn`（呼叫端必須持有回合鎖；重置 streamed、結束後丟棄串流並 Pop relay），summarize 與記憶通知共用；通知由 `MemoryNotifier` 在背景派送。新增測試：使用者回合中觸發通知不混入回覆（先紅後綠）、agent 回合內呼叫 memory_add 不死鎖。go-rewrite 6717fb7。

## 避免方法

- 任何「非使用者觸發」的 prompt 都要走同一個靜默回合入口。
- 假 agent 腳本的觸發條件要夠精確（例：`[chat_id=1001`），避免 briefing 文字也命中而測錯回合。

## 相關檔案

- go-rewrite：`services/brain/brain.go`、`services/brain/memory_notice.go`、`services/brain/memory_notice_turn_test.go`