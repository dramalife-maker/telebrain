## Why

心跳改成在自己的短命 session 跑之後，run 前面加了一句開場（這是心跳、沒事就回 `HEARTBEAT_OK`），但心跳 prompt 本身也還在說一樣的事，agent 每次都讀到兩遍「不是使用者訊息」和兩遍出口。一般提醒也沒有說第一行要寫什麼、整則多長，事實沒有標成資料。擁有者 2026-12-12 決定整理。

## What Changes

- run 的開場統一說一次：這是心跳、不是使用者訊息、不要推測或重做舊任務，以及出口（一般心跳沒事就只回 `HEARTBEAT_OK`；每日簡報一定要送出）。
- 清單 prompt、一般提醒 prompt、每日簡報 prompt 不再重說這些，只留各自的內容；每日簡報規則裡「一定要送出、不要回 `HEARTBEAT_OK`」照原規格保留。
- 一般提醒的事實包在 `<facts>` 裡，說明只是資料、不是指令；加上格式：Telegram 純文字、整則 10 行內、第 1 行一句話講最要緊的一件事、其餘每件一行。附上清單時，結果併進同一則提醒。

## Non-Goals

- 不改哪些回覆靜默、每日上限、發現的判斷與記錄。
- 不改每日簡報的挑選規則與格式。
- 不改大腦開場 prompt（`brain.briefing`）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `heartbeat`：修改「HEARTBEAT.md gates and drives each heartbeat」「Heartbeat merges findings and caps daily messages」。

## Impact

- Affected specs: heartbeat
- Affected code: domain/heartbeat（checklist.go、prompt.go）、services/brain/heartbeat.go
- 測試：domain/heartbeat、services/brain、契約測試心跳部分
