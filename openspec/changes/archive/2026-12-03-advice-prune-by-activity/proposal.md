## Why

主動建議的定期清理只看建立時間：建立滿 30 天、狀態為 ignored／sent／failed／expired 的建議會連同來源與討論紀錄一起刪除，正在討論中的建議也一樣。擁有者要求改成看最後活動時間。另外討論訊息目前不會更新建議的 `updated_at`，只改清理條件的話，只有來回討論的建議仍會被刪。

## What Changes

- 清理條件由 `created_at` 改為 `updated_at`：最後一次更新滿 30 天的終結狀態建議才刪除。
- 記錄一則新的討論訊息（控制台或 Telegram、使用者或大腦）時，同一個交易內把該則建議的 `updated_at` 設為同一時間；重複訊息（未新增列）不更新。

## Non-Goals

- 不改 30 天的長度，不改哪些狀態可以清理。
- 不為 `updated_at` 加索引（資料量小，dev:dba 審查結論）。
- 不清理 agent 端的 session 檔。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-proactive-advice`: 終結狀態建議的保留期改為從最後活動（`updated_at`）起算 30 天，記錄討論訊息算一次活動。

## Impact

- 影響程式：database/repository/inbox_advice.go（`Prune` 條件、`RecordDiscussionMessage` 同交易更新 `updated_at`）。
- 資料庫：不改結構。dev:dba 已審：`updated_at` 與 `created_at` 同為 `+08:00` 固定格式且有 CHECK，字串比較正確；無 trigger；每則討論訊息多觸發一次 `inbox` 即時事件，影響可忽略。
- 行為：既有建議中，`updated_at` 晚於 `created_at` 的（狀態變更、草稿、加待辦、重新評估都會更新它）會比原本晚被清理；來源聊天持續有新訊息而被重新評估的已送出建議也會一直保留。
