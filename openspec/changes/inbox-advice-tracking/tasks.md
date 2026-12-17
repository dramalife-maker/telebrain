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
- [ ] 5.2 [after: 5.1] `make test`、`make linter` 全綠。
- [ ] 5.3 [after: 5.2] 擁有者在 Windows 上跑 `make test`、`make linter` 與契約測試。
- [ ] 5.4 [after: 5.3] 擁有者實際使用：對方說「晚點回你」會變成追蹤，每 2 天提醒，對方在別處回了會自動結案。
