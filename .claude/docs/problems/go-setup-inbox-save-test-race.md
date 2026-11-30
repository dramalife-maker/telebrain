# Test_SetupInbox_Save_TakesEffectWithoutAnApply 偶發失敗

- 狀態：修正中（`setup-wizard-inbox-step` 任務 1.3，限時約 30 分鐘）
- 症狀：untrusted-turn-gate-hardening 驗收時，契約測試第二輪失敗一次，`rows=[存檔前的私訊]`。
- 原因（pm2 判斷）：測試在存檔前只等 `feed.PollCount()>=2`，這不保證第 1 則訊息已經被處理（被白名單擋下）。收件匣每則訊息都在處理當下讀設定，第 1 則如果晚於存檔才處理，就會被收下。屬於測試的等待條件問題，測試是 d118510 新增的，產品行為沒錯。
- 改動：存檔前先等到第 1 則已被處理並擋下，例如觀察到 dropped 的 log 或計數。先用延遲注入（延後第 1 則的處理）做出決定性重現。
- 預期：重現情境修正前必紅、修正後必綠。
- 實際：（待填）
