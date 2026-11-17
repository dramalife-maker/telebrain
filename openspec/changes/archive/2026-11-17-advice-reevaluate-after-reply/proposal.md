## Why

運營者常在主動建議送出之後才在原聊天回覆，但已送出的建議會一直留在收件匣直到手動略過，即使事情已經處理完也不會更新或消失，收件匣累積一堆沒意義的項目。

## What Changes

- 已送出且未略過的主動建議，在其來源聊天／話題出現運營者更晚的回覆後，下一輪主動建議（仍為每 10 分鐘一輪）把新回覆併入原對話再判斷一次。
- 判斷為事情已結束：這則建議標記為已結束，收件匣、收件匣 API 與直接回覆的討論脈絡都不再使用它；主場的 Telegram 通知改成一句不含原建議內容的結束短句。
- 判斷為仍未結束：沿用同一則建議，依新回覆就地改寫摘要、事實、待釐清問題、下一步與回覆草稿，不保留舊版；主場的 Telegram 通知改成同一段新文字。
- 初次分析資格不變：後來的 outbound 仍不能單獨把一則 inbound 排除在初次分析之外。

## Non-Goals

- 不改每 10 分鐘的節奏，不加「未回覆滿 N 分鐘才建議」的等待期。
- 不改 digest 候選的流程。
- 不對已略過的建議再判斷，不提供「已結束」的復原。
- 不保留建議改寫前的版本歷史。
- 不新增主場的新通知訊息；只編輯既有那一則。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-proactive-advice`：新增已送出建議在運營者回覆後的再判斷、結束與改寫要求，以及主場通知的同步編輯；直接回覆排除已結束建議。
- `inbox-http-api`：新增 `resolved_at`；收件匣列表排除已結束建議並顯示改寫後內容；已結束建議不可略過或復原。

## Impact

- 後端：src/inbox/advice.rs、src/inbox/advice_store.rs、src/inbox/advice_agent.rs、src/inbox/runtime.rs、src/db/schema.sql、src/db/store.rs（新增欄位：結束時間、再判斷水位、再判斷嘗試次數）、src/brain.rs（直接回覆比對排除已結束建議）、src/chat/telegram.rs（沿用既有 edit_message_text）。
- 收件匣 API 與控制台收件匣頁：列表排除已結束建議，讀到改寫後的內容。
- 資料庫 migration：上線前須備份 telebrain.db、-wal、-shm。