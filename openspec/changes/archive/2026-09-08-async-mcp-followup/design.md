## Context

Brain 一回合佔住 `(chat_id, thread_id)` 的 session lock；同 key 新訊息會被 defer。外部非阻塞 MCP（例如回傳 session id、需 `get_status` 輪詢）若在同一 `prompt()` 內 loop，使用者無法繼續對話。既有 `schedules`／`schedule_*` 是使用者可見的提醒與 cron 產品面，不適合承載「交辦後追進度」。記憶體 silent notify（`notify_memory_*`）只服務 main-chat，且 `memories` 語意是長期偏好，不能拿來塞任務結果。

## Goals / Non-Goals

**Goals:**

- 交辦非阻塞工作後結束 brain 回合；約每 5 分鐘由短命 agent 查進度並 Telegram 回報。
- 完成時把最終結果 silent 注入原 conversation 的常駐 brain（含 task topic）；過程不注入。
- 資料與 MCP／UI 與 `schedules` 完全分離；SQLite 跨重啟。
- Followup agent 能使用 hybrid MCP（內建 telebrain + user-scope）以呼叫外部 status 工具。

**Non-Goals:**

- 不實作 telebrain 對各家 MCP 的通用 progress 協定解析。
- 不把 followup 列進 `schedule_list`、設定頁排程、或 `schedule_*` 工具。
- 不在回合內強制 agent loop 輪詢；不串流中間進度進 brain ACP 歷史。
- 不新增桌面 UI 管理 followup（第一版僅 MCP + runner）。
- 不改 session busy／defer 既有契約。

## Decisions

### 獨立 followups 表與 runner，不寫入 schedules

Followup 列存：目標 `chat_id`／`message_thread_id`、`agent_type`、自足 `prompt`、`next_run`、`attempt_count`、`status`（`active`／`done`／`abandoned`）、可選 `result_summary` 與 `brain_notified`。Runner 可與既有 scheduler **共用同一 poll 迴圈**呼叫 `tick_followups`，但查詢與推進只碰 `followups`。

Alternatives：重用 `schedules`（已拒）；純記憶體 timer（重啟丟失，已拒）。

### 固定預設間隔 300 秒；未完成則自動再排；最多 24 次

`followup_add` 預設 `interval_seconds=300`（可選覆寫，下限 60）。每次到期開短命 agent；若該次執行結束後列仍為 `active` 且未呼叫完成工具，runner 將 `next_run` 設為 now+interval、`attempt_count+=1`。`attempt_count` 達 24 仍未完成 → `abandoned`，Telegram 送失敗通知，不對 brain 做成功結果 notify。

Alternatives：cron recurring（語意混排程）；無上限（無限噪音）。

### MCP followup_add followup_list followup_cancel followup_complete

- `followup_add`：brain（或 agent）在交辦後建立；必填 title、prompt（含外部 session／job id 與查詢指引）、`chat_id`、`agent_type`；選填 `message_thread_id`、`interval_seconds`、`project`、`agent_model`。
- `followup_complete`：僅 followup 短命 agent 在判定完成時呼叫；寫入 `result_summary`、標 `done`、觸發 Telegram 最終回報路徑（若 agent 尚未 `send_message`，以 summary 送出）與 brain silent notify。
- `followup_cancel`：取消 `active` 列。
- `followup_list`：列出 active（及可選近期 done／abandoned），**不**與 `schedule_list` 合併。

過程中的 Telegram 進度由短命 agent 自行 `send_message`；runner 不解析 agent 輸出判定完成。

### 完成時 R1：對原 chat_id thread_id silent prompt（含 task topic）

新增 `Brain::notify_followup_result(chat_id, thread_id, summary)`：
- slot live 且 lock 可取得：送一則安靜 prompt（例如前綴標明為交辦完成結果），不經使用者可見 placeholder 流程。
- busy 或尚未 live：持久化 `brain_notified=0` + `result_summary`；於該 key 下一輪 `run_prompt` 開始前或 lock 釋放後補送一次，成功後標 `brain_notified=1`。

不寫入 `memories` 表。

### Followup agent 執行語意對齊排程 agent、但資料來源不同

開全新 ACP session、bypass permissions、hybrid 附加 telebrain MCP、不 persist run／不 resume 前次 followup session。`agent_type` 必須在 catalog。Prompt 必須自足。

### Briefing 引導交辦後建 followup 並結束回合

內建預設 briefing 區分：`schedule_add` = 使用者時間提醒／cron；followup = 非阻塞 MCP 交辦後追蹤。指示：交辦 → `followup_add` → 告知使用者稍後回報 → 結束回合；禁止同回合長時間 loop `get_status`。

## Implementation Contract

**Behavior**

1. Brain 呼叫 `followup_add` 後，該 conversation 可立即接受新訊息（不因 followup 而 busy）。
2. 約 300 秒後短命 agent 執行；進度僅出現在 Telegram。
3. Agent 呼叫 `followup_complete` 後：列為 `done`；使用者收到最終 Telegram 內容；原 brain session 收到一次含 `result_summary` 的 silent prompt（立即或佇列後補送）。
4. 24 次仍未 complete：`abandoned` + Telegram 失敗說明；不注入成功結果。
5. `schedule_list`／設定頁排程永不顯示 followup 列。

**Interface / data shape**

- 表 `followups`（欄位至少含上述 Decisions 所列）。
- MCP 工具名：`followup_add`、`followup_list`、`followup_cancel`、`followup_complete`；納入 brain／followup agent 權限白名單。
- Silent notify 文案須可辨識為「交辦完成結果」，內容為 `result_summary`。

**Failure modes**

- `followup_add` 參數非法／未知 agent → 回錯誤字串，不建列。
- 短命 agent 執行拋錯或超時 → 計一次 attempt、排下一槍（未達上限前不 abandoned）；Telegram 可送本次失敗摘要（實作可選，但不得標 done）。
- `followup_complete` 對非 active／未知 id → 錯誤字串。
- Brain notify 補送失敗 → 列保持 `brain_notified=0`，後續 drain 再試；不得因此把 followup 改回 active。

**Acceptance criteria**

- 單元／整合測試：`followup_add` 寫入且不出現在 schedule 列表；到期觸發開 agent 且 `mcp_servers` 含 telebrain；`followup_complete` 後 `done` + notify（live）或佇列（busy）；滿 24 次 abandoned；預設 briefing 含 followup／schedule 區分字樣。
- 手動煙測：對非阻塞 MCP 交辦 → 結束回合可繼續聊 → ~5 分後 Telegram 進度 → 完成後 brain 後續對話知悉最終結果。

**Scope boundaries**

- In：DB、MCP tools、runner、brain notify／briefing、hybrid 對 followup session、白名單。
- Out：設定頁 UI、通用 MCP progress middleware、改 busy／defer、把過程寫入 brain。

## Risks / Trade-offs

- [短命 agent 無 brain 上下文] → Mitigation：`followup_add` 的 prompt 必須自足；briefing 要求寫入 session／job id。
- [Followup agent 與使用者同時打同一 thread 的 Telegram] → Mitigation：可接受交錯；完成 notify 進 ACP 不依賴訊息順序。
- [Hybrid 依賴 agent CLI 合併 user MCP] → Mitigation：與排程相同假設；若外部 MCP 未載入，agent 無法 get_status，靠 attempt 上限 abandoned。
- [Silent prompt 可能引發 assistant 多餘回覆] → Mitigation：文案標明「系統通知／勿向使用者重複播報過程」；實作後若噪音大再收斂（本 change 不預先做抑制層）。

## Migration Plan

- Schema 新增 `followups` 表（空表，無資料遷移）。
- 重啟後 runner 自動撿 `active` 且 `next_run` 已到期的列。
- Rollback：停 runner + 忽略表；`schedule_*` 不受影響。

## Open Questions

（討論已決：間隔 ~5 分、不共用排程、SQLite、短命 agent、R1 notify。實作預設：interval 300s、max attempts 24、可選 interval 覆寫。無未決問題阻塞 apply。）
