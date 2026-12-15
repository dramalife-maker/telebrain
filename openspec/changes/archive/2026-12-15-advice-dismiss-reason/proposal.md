## Why

擁有者 2026-12-14 發現「今天學到的習慣」的提議品質受「略過」影響：略過有時不是「不重要」，而是事情已經在別處處理掉了，但每日整理只看到「略過」，於是學出「這類訊息不用建卡」這種錯的習慣。擁有者決定（grill-me 定案）：

1. 「略過」換成並排的兩顆按鈕「已處理」「不需要」，按一下就帶原因，不再追問。
2. 「已處理」不進每日整理，不當正面也不當負面訊號；「不需要」才是「這類不用建卡」的訊號。
3. 改版前的略過紀錄當作原因不明，不進每日整理，隨既有 30 天清理自然消失。
4. 建議有略過的地方都一起改：Telegram、網頁主控台、Mini App。
5. 已採用的習慣不寫程式處理，擁有者自己到記憶頁檢查。

## What Changes

- 建議（Advice）的略過帶原因 `handled`（已處理）或 `not_needed`（不需要）。決定紀錄 `dismiss` 的 detail 存 `{"reason": ...}`；沒有原因的略過（改版前的紀錄、沒帶原因的請求）detail 維持 NULL，視為原因不明。
- 還原（restore）的紀錄帶回它所還原的那次略過的原因，讓每日整理能一起排除「已處理」的略過與它的還原。
- 每日整理只讀「不需要」的略過與還原；「已處理」與原因不明的略過、還原在讀取時就排除（在 50 筆上限之前），所以只有這類紀錄的日子不跑分析、不發訊息。整理 prompt 把 `not_needed` 寫成「不需要（擁有者判斷這則不用處理）」。
- 主控台建議詳情：「略過」換成「已處理」「不需要」兩顆；復原提示改為 `已標為已處理「<標題>」`／`已標為不需要「<標題>」`。待辦候選的「略過」不變。
- Mini App 建議詳情底部列：略過換成「已處理」「不需要」兩顆。
- `POST /api/inbox/advice/{id}/dismiss`（主控台與 Mini App 共用）接受 body `{"reason":"handled"|"not_needed"}`；沒有 body 或沒有 reason 照舊略過、記為原因不明；其他值回 HTTP 400、不改任何東西。
- Telegram 建議通知：「加入待辦」下面加一列「已處理」「不需要」兩顆按鈕，按下就帶原因略過並移除鍵盤。
- 主控台「全部略過」過期項目維持原樣：對建議送不帶原因的略過，記為原因不明、不進每日整理。
- 大腦的 `inbox_advice_dismiss` 工具加必填 `reason`（`handled`／`not_needed`），工具說明與建議討論的外部參考說明告訴大腦怎麼依擁有者的話選、不確定就先問。

## Non-Goals

- 已採用的習慣：不寫程式重新檢查，擁有者自己到記憶頁看（決定 5）。
- 改版前的略過紀錄：不回填原因、不提前刪除，靠既有 30 天清理（決定 3）。
- 待辦候選（確認清單）的「略過」、「記下來」時順帶結束知會建議、重新評估結案、待辦連動結案：都不變。
- 初次分析的「最近略過」區塊（Initial analysis knows recently skipped Advice）：兩種原因都照舊列入，不分開。
- `inbox_advice_get` 的狀態字樣照舊是「已略過」，不顯示原因。
- 資料表結構：不加欄位、不寫 migration（原因只存在決定紀錄的 detail）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `habit-learning`：修改「Owner decisions on Advice are recorded」「Daily habit proposals」。
- `inbox-console`：修改「Dismiss and restore inbox items」。
- `inbox-http-api`：新增「Advice dismissal carries a reason」。
- `mini-app-ui`：新增「Mini App dismisses Advice with a reason」。
- `inbox-advice-thread`：修改「Brain dismisses advice on request」。
- `inbox-proactive-advice`：修改「Add to todos from the Telegram Advice notification」。

## Impact

- Affected specs: habit-learning、inbox-console、inbox-http-api、mini-app-ui、inbox-advice-thread、inbox-proactive-advice
- Affected code:
  - 領域：domain/inbox/habit.go（略過原因型別、detail 說明）、domain/inbox/advice_repository.go（`Dismiss` 帶原因）、domain/inbox/habit_analysis.go（`decisionText`、prompt 規則字樣）、domain/inbox/advice_discussion.go（外部參考說明）
  - 寫入：database/repository/inbox_advice.go（`Dismiss` 寫 reason、`Restore` 帶回原因）、database/repository/inbox_decision.go
  - 讀取：database/repository/inbox_habit.go（`DecisionsSince` 排除已處理與原因不明的略過／還原）
  - 用例與 API：application/inbox/command/advice.go（`DismissAdvice`）、controllers/inbox/controller.go（`DismissAdvice` 讀 body）；路由表不變，routers/miniapp_test.go 的清單不用改
  - Telegram：services/inbox/advice_buttons.go（`adviceKeyboardOf` 加一列、`parseAdviceData` 認得 `handled`／`not_needed`、`adviceReply` 走略過用例）、services/inbox 裡更新通知時重算鍵盤的地方
  - 大腦工具：services/mcp/advice_tools.go、services/mcp/server.go（`inbox_advice_dismiss` 的 schema 與說明）
  - 畫面：views/js/inbox/detail.js（兩顆按鈕、復原提示）、views/mini/inbox.js（底部列）、views/css、views/mini/mini.css
- 測試與文件：database/repository、domain/inbox、services/mcp、services/inbox 的單元測試；contract-tests（inbox_advice_thread_test.go、inbox_advice_test.go、Telegram 建議按鈕的契約測試）；scripts/test-views.cjs、scripts/test-mini.cjs；AGENTS.md（habit learning 一節）、CHANGELOG.md
