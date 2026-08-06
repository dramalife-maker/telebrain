## Context

`/task --agent` 已能在開 topic 時選定 agent，並把名稱寫進 `sessions.agent`；resume 時 `_resolve_agent` 會讀回。topic 開好之後沒有指令可以改 agent：`/reset` 走 `Brain.reload_session()`，會先 `delete_session` 再 `_ensure_slot`，既丟掉 `project_id`，重建時也沒有新的 agent 參數可傳。

`App._route` 已對 `/reset`、`/bypass`、`/task` 做確定性旁路；指令層驗證 agent 名稱的前例在 `commands.take_task(..., agent_names)`。

## Goals / Non-Goals

**Goals:**

- `/agent <名稱>` 切換目前 `(chat_id, thread_id)` 的 agent 並重建 ACP session。
- 一般對話（`thread_id=None`）與任務 topic 皆可用。
- 保留既有 `project_id`（cwd／writable 綁定不變）。
- 名稱不合法時只回 usage，不動 session。

**Non-Goals:**

- 不改變 `/task --agent` 開新 topic 的行為。
- 不延長或改寫 `/reset` 語意去接 `--agent`（獨立指令，避免跟「清掉重來」混淆）。
- 不實作「查詢目前 agent」的專用子指令；`/agent` 缺參數一律 usage。
- 不遷移歷史資料、不改 schema。

## Decisions

### 新增 commands.take_agent，語意對齊 take_reset 與 take_task 的驗證層

回傳：合法名稱字串、`"usage"`、或 `None`（不是 `/agent`）。驗證集合用 `config.enabled_agents()` 的 keys。缺參數或名稱不在集合內 → `"usage"`。

替代方案：做成 `/reset --agent`。捨棄原因：`/reset` 今天承諾「刪列再建」會清 `project_id`；跟「換 agent、保住專案綁定」語意衝突。

### Brain.switch_agent 關 slot 後帶 agent_name 再開且不 delete_session

流程：忙碌則 cancel（同 `reload_session`）→ `_close_slot` → `_ensure_slot(chat_id, thread_id, agent_name=agent_name)`。

關鍵約束：**不得**呼叫會 `delete_session` 的 `reload_session`。再開時一定傳 `agent_name`，讓 `_resolve_agent` 以呼叫端指定為準。

不 resume 舊 ACP session：換 backend 無法可靠接續同一條 ACP id，一律關再建新 session（新 `acp_session_id`）。`_ensure_slot` 在記憶體 slot 已清、DB 列仍在時可能嘗試 resume；為強制換 backend，`switch_agent` 應在 `_close_slot` 之後清掉或覆寫策略使得一定走 `open_session`——實作上在 `_close_slot` 後將列的 `acp_session_id` 標成不可 resume，或暫時 `delete` 的 acp id 欄位不可行時：先讀出 `project_id`，以新 agent 呼叫等同新開但保留 project 的路徑。推薦：`_close_slot` 後呼叫內部路徑「強制 open + upsert 保留 project_id」，必要時在 `switch_agent` 內先 `get_session` 取 `project_id`，再 upsert 一筆帶新 `agent` 與佔位／舊 acp id 後立即 open 失敗則改 open_session——最簡且正確的做法是：關 slot 後 `store` 更新 `agent` 並清除 `acp_session_id` 使 resume 走不通而改 open，或新增 `_ensure_slot(..., force_new=True)`。Apply 時採：關 slot → 讀 `project`/`project_id` → 直接 `open_session` 用新 agent → `upsert_session` 寫新 acp_id／新 agent／舊 project_id（不經 resume）。

### main route 旁路 take_agent 優先於 commands.run

與 reset／bypass／task 同級。`"usage"` → `commands.agent_usage(enabled_agents())`。合法名稱 → `Brain.switch_agent(...)`。

## Implementation Contract

**行為：**

- 使用者在 topic T 打 `/agent cursor`，且 `cursor` enabled：該 `(chat, T)` 之後的訊息走 cursor 的 backend／model／effort；`sessions.agent="cursor"`；若原先有 `project_id`，切換後仍在。
- 使用者在一般對話打 `/agent cursor`：主對話 session 換成 cursor。
- `/agent nope`：回 usage + 可用清單；不關 session、不改 DB。
- 忙碌中下指令：cancel 後再切，成功則回確認文案。

**介面：**

- `commands.take_agent(text, agent_names) -> str | Literal["usage"] | None`
- `commands.agent_usage(agent_names) -> str`
- `Brain.switch_agent(chat_id, thread_id, agent_name: str) -> str`

**失敗模式：**

- 指令層非法名稱：不進 Brain。
- `switch_agent` 開 session 失敗：回錯誤摘要；成功 open 後再 upsert 最終列。

**驗收：**

- 單元：`take_agent` 五類輸入。
- 單元：`switch_agent` 保留 `project_id`、更新 `agent`、新 backend；不 `delete_session`。
- 整合：`_route` 合法切換；非法不呼叫 Brain、不開 topic。

**範圍邊界：**

- 範圍內：指令解析、Brain 切換 API、route 串接、測試。
- 範圍外：`/task`、`/reset` 語意變更、查詢目前 agent、scheduler。

## Risks / Trade-offs

- [一般對話切到非協調者 agent] → 使用者明確選擇 anywhere；可再 `/agent <預設名>` 切回。
- [不 resume 舊 ACP，對話上下文斷開] → 與「重建 session」期望一致。
- [`/reset` 之後仍落回 Brain 預設] → 非本次修改。
