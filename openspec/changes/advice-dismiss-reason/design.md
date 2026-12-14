## Context

- 略過建議的寫入：`InboxAdviceRepository.Dismiss`（database/repository/inbox_advice.go:776）在 `decided` 交易內 `recordDecision(..., DecisionDismiss, nil, ...)`，detail 為 NULL；`Restore`（inbox_advice.go:803）同樣不帶 detail。`recordDecision`（database/repository/inbox_decision.go:16）可帶任意 JSON detail，`inbox_owner_decisions.detail` 只檢查 `json_valid`，`action` 的 CHECK 已含 `dismiss`、`restore`，所以存原因不需要 migration。
- 略過的入口：
  - 主控台建議詳情「略過」（views/js/inbox/detail.js:5-15 `adviceDismissButton`、:133 `handleDismissItem`、:166 `finishDismiss`）與「全部略過」過期項目（detail.js:256 `runDismissAllExpired`），都打 `POST /api/inbox/advice/{id}/dismiss`。
  - Mini App 底部列的 ✕（views/mini/inbox.js:484，`aria-label` 略過），打 `POST /mini/api/inbox/advice/{id}/dismiss`，與主控台同一個 handler（`Controller.DismissAdvice`，controllers/inbox/controller.go:401 → `adviceAction`:410 → `command.DismissAdvice`，application/inbox/command/advice.go:165）。
  - 大腦工具 `inbox_advice_dismiss`（services/mcp/advice_tools.go:182、server.go:281）；建議討論的外部參考說明（domain/inbox/advice_discussion.go:38）教大腦在擁有者要求略過時呼叫它。
  - Telegram 建議通知只有「加入待辦」一顆（services/inbox/advice_buttons.go:40 `adviceKeyboardOf`），沒有略過鈕；Telegram 上略過建議目前只能回覆通知請大腦略過。`services/inbox/telegram.go:45` 的「略過」是待辦候選確認清單的，不是建議。
- 「記下來」知會建議時順帶設 `dismissed_at`（database/repository/inbox_advice_memo.go:44-47），記的是 `memo` 不是 `dismiss`，不受影響。
- 每日整理讀紀錄：`InboxHabitRepository.DecisionsSince`（database/repository/inbox_habit.go:63）取當天最新 50 筆；`HabitRunner`（services/inbox/habits.go:170）沒有紀錄就不跑。紀錄的文字在 `decisionText`（domain/inbox/habit_analysis.go:107），略過一律寫「略過」。

## Decisions

### 原因的值

- `inbox.DismissReason`：`handled`（已處理）、`not_needed`（不需要）。原因不明不是一個值，是「沒有原因」。
- 決定紀錄：
  - `dismiss`：有原因時 detail 為 `{"reason":"handled"}` 或 `{"reason":"not_needed"}`；沒有原因時 NULL（與改版前的紀錄相同）。
  - `restore`：在同一交易內讀這筆建議最新一筆 `dismiss` 紀錄的原因，有就存 `{"reason":...}`，沒有（舊紀錄、已被 30 天清理刪掉、原因不明）就 NULL。
- `inbox_advice_batches` 不加欄位：原因只用在每日整理，主控台與 Mini App 不顯示已略過建議的原因。

### 寫入

- `AdviceRepository.Dismiss(ctx, id, reason *DismissReason, now)`；`DismissAdvice.Handle` 同樣帶原因。原本的交易、狀態檢查與錯誤不變。
- `POST /api/inbox/advice/{id}/dismiss`（主控台與 Mini App 共用）：
  - body `{"reason":"handled"}` 或 `{"reason":"not_needed"}` → 帶原因略過。
  - 沒有 body、body 沒有 `reason`、或 `reason` 為 null → 照舊略過，原因不明。這讓「全部略過」與快取中的舊頁面照常運作。
  - 其他值或 body 不是 JSON → HTTP 400，不改任何東西。
  - 其餘回應（404、400 狀態不符、503）不變。
- `inbox_advice_dismiss`：加必填 `reason`，schema 列舉 `handled`、`not_needed`。缺少或不認得 → `錯誤：請指定 reason：handled（已處理）或 not_needed（不需要）。`，不改任何東西。成功 → `已將建議 #<id> 標為已處理，可在收件匣的「已略過」還原。`／`…標為不需要…`。
  - 工具說明：擁有者說已經處理好、在別處回過、已經做了 → `handled`；說不用管、不重要、不用記 → `not_needed`；聽不出是哪一種就先問擁有者，不要猜。
  - 建議討論的外部參考說明（advice_discussion.go:38）同樣改寫，並保留「未成功呼叫前不得回覆已略過」。

### 每日整理

- `DecisionsSince` 在 SQL 裡、`LIMIT` 之前排除：`action IN ('dismiss','restore') AND (detail IS NULL OR json_extract(detail,'$.reason') IS NOT 'not_needed')`。所以被排除的紀錄不佔 50 筆，也不會讓「沒有紀錄就不跑」失效。
- `decisionText`：`dismiss`＋`not_needed` →「不需要（擁有者判斷這則不用處理）」；`restore`＋`not_needed` →「把標為不需要的建議復原」。其他略過與還原不會出現在輸入裡。
- prompt 規則加一句：「紀錄只含擁有者標為『不需要』的略過；擁有者標為『已處理』的略過不在紀錄裡，不要從某類建議沒出現在紀錄推論任何習慣。」

### 介面

- 主控台建議詳情：`略過` 換成兩顆次要按鈕 `已處理`（圖示 check）與 `不需要`（圖示 x），並排在原本略過的位置，順序「已處理、不需要」；id 為 `inbox-advice-handled`、`inbox-advice-not-needed`（原 `inbox-advice-dismiss` 移除）。按下送帶原因的略過，之後的流程與現在相同（移出清單、選下一則、復原提示約 6 秒），提示文字 `已標為已處理「<標題>」`／`已標為不需要「<標題>」`，`復原` 照舊送 restore。
- 待辦候選的 `略過` 與「全部略過」的按鈕、字樣都不變；「全部略過」對建議送不帶原因的略過，記為原因不明、不進每日整理（擁有者 2026-12-14 決定維持）。
- Telegram 建議通知（擁有者 2026-12-14 決定也加）：鍵盤第一列照舊是 `加入待辦` 或狀態鈕 `已加入待辦 <ref>`，第二列是 `已處理`、`不需要`，callback `advice:handled:<id>`、`advice:not_needed:<id>`。第二列在建議沒被略過、沒結案時都顯示，已加入待辦也顯示（與 Mini App 有待辦時仍可略過一致）。按下走與 API 相同的帶原因略過；成功回 `已標為已處理`／`已標為不需要` 並移除整個鍵盤。建議已略過、已結案或找不到時，照既有規則回覆狀態並移除鍵盤。授權沿用「Telegram button callbacks are authorized」（只有允許的使用者、只有該建議自己的通知）。重新評估更新通知時，已略過的建議不帶按鈕。
- Mini App：底部列的 ✕ 拿掉，在底部列上方加一列 `已處理`、`不需要` 兩顆文字按鈕，平分寬度（排法見 Open Questions 1）；離開詳情的提示改為 `已標為已處理`／`已標為不需要`。

## Open Questions

1. **手機底部列：** 待辦卡的底部列原本是「討論、主要、次要、✕」，換成兩顆文字按鈕後最多五顆，窄螢幕會擠。候選排法：
   - A 同一列五顆：討論（圖示）、主要、次要、已處理、不需要。
   - B 兩列：已處理、不需要平分寬度放在原底部列上方一列；原底部列拿掉 ✕。
   - C 保留 ✕：按下後彈出「已處理／不需要」選單，多按一下。
   提案先寫 B，等擁有者選定再改 spec。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - database/repository：帶原因的略過寫入 `{"reason":...}`；不帶原因寫 NULL；還原帶回最新一筆略過的原因，找不到就 NULL；`DecisionsSince` 排除已處理與原因不明的略過／還原，且排除在 50 筆上限之前（暫存 DB）。
  - domain/inbox：`decisionText` 與 prompt 規則字樣；只有被排除紀錄的日子不跑（services/inbox 可控時間＋假 agent）。
  - controllers／contract-tests：API 三種 body（帶原因、不帶、錯的值）；`inbox_advice_dismiss` 帶原因成功、缺原因錯誤、狀態不符照舊（`GOWORK=off`）。
  - 畫面：`scripts/test-views.cjs` 兩顆按鈕與提示字樣、候選的略過不變、「全部略過」照常；`scripts/test-mini.cjs` 底部列兩顆按鈕。
  - services/inbox：Telegram 鍵盤兩列、兩個新 callback 的略過、已略過或結案時移除鍵盤、更新通知時已略過不帶按鈕（假 bot）。
  - 不得發真的 Telegram。
