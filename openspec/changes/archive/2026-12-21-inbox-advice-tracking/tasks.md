## 1. 資料

- [x] 1.1 `domain/inbox` 加 `KindTrack` 與 `Tracking`（waiting_on、waiting_for、due_date、since、counterpart_ids、seen），`Valid()` 接受三種 kind。驗證：kind 與 tracking 長度、日期格式的表格測試。
- [x] 1.2 落實「Captured records carry the sender id」：`userclient.Observed` 與 `Record` 加 `from_id`，收錄時寫入；測試注入也帶得到。驗證：收錄群組訊息後紀錄有 `from_id` 的測試。
- [x] 1.3 [after: 1.1] migration：`inbox_advice_batches.track_next_remind_at`（可為 null）與紀錄的 `from_id` 欄位；`docs/design/go-inbox-db.md` 同步。驗證：暫存資料庫跑 migration 前後的 repository 測試。

## 2. 分析與重新評估

- [x] 2.1 [after: 1.1] 落實「Structured suggestions from isolated analysis」與「Initial analysis recognises a counterpart commitment」：prompt 加追蹤規則與範例，`ParseAndValidateAdvice` 驗證 `track` 結果；系統補 since 與 counterpart_ids。驗證：`Test_BuildAdvicePrompt_FixedText`、`Test_BuildAdvicePrompt_ExamplesAreValid`、track 結果缺欄位的失敗測試。
- [x] 2.2 [after: 2.1] 落實「Re-evaluation turns a replied Advice into tracking」與「Re-evaluation states when a matter is closed」：`ReevalWithReply` 允許 `track`，其他等級拒絕。驗證：`domain/inbox` 重新評估表格測試加 `track` 列。
- [x] 2.3 [after: 2.2] 落實「Re-evaluation of tracked Advice」：追蹤中的 prompt 與允許的決定（resolved、update 帶 kind action、update、unchanged），inbound-only 可結案。驗證：`services/inbox` 重新評估測試。
- [x] 2.4 [after: 1.2, 2.3] 落實「Counterpart reply elsewhere is checked」：依 `from_id` 找別處的回覆、`tracking.seen` 最多 50 筆、共用每 tick 上限、不改 inputs。驗證：私訊回覆讓群組來的追蹤結案、看過的不再評估的測試。

## 3. 提醒與按鈕

- [x] 3.1 [after: 1.3] 落實「Tracking reminders repeat until closed」：計算下一次提醒、每 tick 最多 3 則經提醒投遞層送出、成功才往後移、結束追蹤時清空。驗證：無期限 2 天、有期限隔天 09:00 再每 2 天、非活躍時段延後、結案後不提醒的測試。
- [x] 3.2 [after: 3.1] 落實「Wait and close from a tracking reminder」：`track:wait`、`track:close` 回呼，只有 admin_id；還原時重設提醒。驗證：`services/telegram` 回呼測試與契約測試。
- [x] 3.3 [after: 3.1] 落實「Nudge draft needs the owner's confirmation」：催促草稿分析、`（助理代問）` 前綴、草稿檢查、`TrackingDrafts` 30 分鐘、`track:send`／取消，送出走 `SendAdviceOutbound`（manual）。驗證：草稿檢查擋連結、過期草稿不送、送出後提醒 +48 小時的測試。

## 4. API 與畫面

- [x] 4.1 [after: 1.1] 落實「Advice kind can be changed」、「Owner edits what is awaited」與「Brain proposes a kind change」：kind API 收 `track`、新的 tracking API、`inbox_advice_propose` 收 `track`、加入待辦結束追蹤。驗證：`controllers/inbox`、`services/mcp` 測試與契約測試。
- [x] 4.2 [after: 4.1] 落實「Tracking Advice kind」：`pending_count`、已過期、自動代問、心跳簡報與久未處理都排除追蹤中。驗證：`application/inbox/query` 與 `domain/heartbeat` 測試。
- [x] 4.3 [after: 4.1] 落實「Telegram notification labels informational Advice」：`【追蹤】` 開頭與等誰／等什麼／期限。驗證：`FormatInboxAdviceNotification` 測試。
- [x] 4.4 [after: 4.1, 3.3] 落實「Inbox list」與「Informational Advice label」：主控台「追蹤中」群組、三態標籤選單、追蹤欄位編輯、催與結案。驗證：`scripts/test-views.cjs`。
- [x] 4.5 [after: 4.1, 3.3] 落實「Mini App inbox tab」：Mini App「追蹤中」群組、標籤、編輯 sheet、底部列催與結案。驗證：`scripts/test-mini.cjs`。

## 5. 文件與驗證

- [x] 5.1 [after: 2.4, 3.2, 3.3, 4.2, 4.3, 4.4, 4.5] `docs/subsystems/inbox-advice.md` 更新；`CHANGELOG.md` `[Unreleased]` 白話說明。
- [x] 5.2 [after: 5.1] `make test`、`make linter` 全綠。
- [x] 5.3 [after: 5.2] 在 Windows 上跑 `make test`、`make linter` 與契約測試（合併時由 pm2 執行，226 個契約測試通過）。
- [x] 5.4 [after: 5.3] 擁有者實際使用：對方說「晚點回你」會變成追蹤，每 2 天提醒，對方在別處回了會自動結案。

## 6. 合併後修正（部署前必須完成）

- [x] 6.1 落實「Late results never replace the owner's changes」：重新評估寫入帶評估前條件（含 group 與別處回覆兩條路徑）、`seen` 與擁有者欄位分開寫、不移動提醒時不寫 `track_next_remind_at`。驗證：在假 analyzer 執行期間改欄位、改類型、按再等的測試；各拿掉一個條件時測試轉紅。
- [x] 6.2 落實「Advice with a todo is not tracked」與「Advice kind can be changed」：kind API、提議採用、重新評估都不能讓有待辦的建議變成追蹤，主控台與 Mini App 顯示訊息；待辦結案與重開清空提醒。驗證：repository、controllers、`test-views`、`test-mini` 測試。
- [x] 6.3 落實「Wait and close from a tracking reminder」的 admin 檢查：五個 `track:` 動作。驗證：聊天允許但不是 admin 的使用者按每個按鈕的表格測試，送出用假 sender。
- [x] 6.4 落實「Nudge draft needs the owner's confirmation」的提醒往後移：三個送出入口共用，不提前較晚的提醒。驗證：主控台／Mini App 送出與期限較遠的測試。
- [x] 6.5 落實「Counterpart reply elsewhere is checked」的失敗重試：成功才標看過，第 3 次失敗後標看過。驗證：失敗一次後結案、失敗三次後停止的測試。
- [x] 6.6 落實「Tracking reminders repeat until closed」的同一交易與失敗處理，以及「Brain proposes a kind change」的同一交易：送達、採用提議；失敗延 1 小時；單筆錯誤不中斷整批。驗證：注入寫入錯誤後兩邊都沒存的測試、3 筆失敗不擋第 4 筆的測試。
- [x] 6.7 [after: 6.1, 6.2, 6.3, 6.4, 6.5, 6.6] `docs/subsystems/inbox-advice.md` 同步；`make test`、`make linter`、契約測試、`test-views`、`test-mini` 全綠。
