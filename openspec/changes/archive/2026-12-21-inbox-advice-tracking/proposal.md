## Why

收件匣的建議（Advice）只有兩種類型：待辦（`action`，擁有者要處理）和知會（`fyi`，擁有者知道就好）。擁有者 2026-12-16 提出還缺一種：「有人欠我一個回應，我要等到它才能往下走」。例如他回了對方、問了問題，或對方說「我晚點回你」「週五前給報價」。這類事情現在不是被重新評估結案（擁有者已回覆），就是混在待處理裡，等對方的事沒有人盯。

`followup`（async-mcp-followup）不是這個：它是助手排程去輪詢外部工具或背景工作的短期 agent（預設 5 分鐘一次、24 次後放棄），跟收件匣的關聯只有「建議討論裡建立的 followup 把結果回報給那則討論」。這個變更不碰 followup。

擁有者的決定（2026-12-16，逐題）：

1. 追蹤從既有建議產生：擁有者回了對方、還在等對方回時，重新評估轉成追蹤；也能手動切換類型。初次分析收進來的訊息時，也抓對方的承諾（「我晚點回你」、有期限的「週五前給報價」）。擁有者自己主動發出的問句之後再補。
2. 判斷原則：有人欠擁有者一個回應、他要等到它才能往下走才追蹤；會自己送到眼前的通知、公告不追蹤。
3. 「持續關注」（進度、公告這種沒人欠他回應的事）先不算追蹤，照舊走知會。
4. 結案：對方在任何地方回了就結案，不限原本那個話題（限 telebrain 看得到的聊天）。
5. 提醒：有期限的，過了期限提醒一次要不要催；沒有期限的，每 2 天沒回就提醒一次；一直提醒到結案為止。
6. 提醒訊息上的按鈕：催、再等、結案。「催」的草稿開頭加「（助理代問）」。
7. 清單多一組「追蹤中」，放在待處理和已轉待辦之間。

## What Changes

- 建議多一種類型 `track`（追蹤），帶 `tracking`：等誰、等什麼、期限（可空）、開始等的時間、對方的 Telegram 使用者 id。
- 初次分析可以回 kind `track`：收進來的訊息裡對方承諾之後回覆或交付。
- 重新評估多一個決定 `track`：擁有者回了對方，但這件事還在等對方回（擁有者問了問題、交代了事、對方說晚點回）。追蹤中的建議被對方的新訊息觸發重新評估時，可以 `resolved`（等的東西到了）、`update` 並轉回 `action`（對方的回覆需要擁有者處理），或 `unchanged`。
- 對方在別的話題或聊天回覆：收錄的訊息開始記寄件者的 Telegram 使用者 id；追蹤中的建議遇到同一個人在任何白名單聊天的新訊息，就拿那些訊息做一次重新評估。
- 手動切換：類型標籤在待辦 → 知會 → 追蹤之間輪流；`POST /api/inbox/advice/{id}/kind` 和 `inbox_advice_propose` 接受 `track`。
- 提醒：有期限的過期後提醒，沒期限的從開始等起每 2 天提醒；都一直重複到結案，走統一投遞層（安靜時段延後、與其他提醒去重）。提醒附按鈕「催」「再等」「結案」：
  - 催：寫一則開頭是「（助理代問）」的催促草稿，擁有者確認後才從他的帳號送出（建議回覆送出流程，記為手動送出）。
  - 再等：這一輪不催，下次提醒從按下時起算 2 天。
  - 結案：以「已處理」略過這則建議（可還原，不進習慣學習）。
- 畫面：Telegram 通知開頭 `【追蹤】`，並列出等誰、等什麼、期限；主控台和 Mini App 清單多一組「追蹤中 <n>」，不算進待處理，也不會顯示為已過期。
- 自動代問、每日簡報的「待處理建議」與 `inbox_stale` 照舊只看 `action`，追蹤不算進去。

## Non-Goals

- 擁有者自己主動發出的問句建立追蹤（決定 1，之後再補）。
- 「持續關注」類（決定 3）。
- followup 的任何改變。
- 每日簡報列出追蹤項目。
- 自動催促：「催」一定要擁有者確認才送出，不走自動代問。
- 群組裡沒有回覆擁有者、沒有標他、也沒有提到他別名的訊息：照舊不收錄，所以這種回覆看不到。

## Capabilities

### New Capabilities

- `inbox-tracking`：追蹤類型、進入與結束、跨聊天的對方回覆、提醒與提醒按鈕。

### Modified Capabilities

- `inbox-proactive-advice`：修改「Structured suggestions from isolated analysis」「Telegram notification labels informational Advice」「Re-evaluation states when a matter is closed」。
- `inbox-http-api`：修改「Advice kind can be changed」。
- `inbox-advice-thread`：修改「Brain proposes a kind change」。
- `inbox-console`：修改「Inbox list」「Informational Advice label」。
- `mini-app-ui`：修改「Mini App inbox tab」。

## Impact

- Affected specs: inbox-tracking（新）、inbox-proactive-advice、inbox-http-api、inbox-advice-thread、inbox-console、mini-app-ui
- Affected code:
  - 領域：domain/inbox/advice_memo.go（`KindTrack`、`Valid`）、domain/inbox/advice_analysis.go（prompt、解析 `tracking`）、domain/inbox/advice_reeval.go（`track` 決定、追蹤中的重新評估規則）、domain/inbox/advice_format.go（`【追蹤】` 與等誰／等什麼／期限）、domain/inbox/record.go 與 domain/userclient（寄件者 id）、新檔 domain/inbox/advice_tracking.go（提醒時間規則、催促草稿檢查）、domain/inbox/habit_analysis.go（類型字樣）
  - 資料：migration 加 `inbox_advice_batches.track_next_remind_at`；database/repository/inbox_advice*.go（kind 切換、追蹤清單、提醒時間）
  - 服務：services/inbox/advice_reeval.go 與 advice_close.go（跨聊天觸發、追蹤決定）、新檔 services/inbox/tracking.go（提醒）、services/inbox/advice_buttons.go（`track:nudge|wait|close` 按鈕）、services/userclient/mapping.go（寄件者 id）
  - API 與工具：controllers/inbox/controller.go、application/inbox/command（kind、催促草稿）、services/mcp/advice_tools.go、services/mcp/server.go
  - 畫面：views/js/inbox/list.js、views/js/inbox/memo.js、views/js/shared/advice-memo.js、views/mini/inbox.js、views/css、views/mini/mini.css
- 測試與文件：domain/inbox、database/repository、services/inbox、services/mcp 的單元測試；contract-tests（建議、按鈕、kind API）；scripts/test-views.cjs、scripts/test-mini.cjs；docs/subsystems/inbox-advice.md、CHANGELOG.md
- 與行事曆變更（PR #17，calendar-todo-span）的重疊：兩邊都修改 `mini-app-ui` 規格，但是不同的 Requirement；程式上可能都動到 views/mini/mini.css，實作時以先合併的為基準重新套用。
