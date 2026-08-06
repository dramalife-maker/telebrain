## Why

現在只有 `/task` 能把一個 session 綁到某個專案的 cwd，而且一定會開一個新 topic。使用者手動建好的 thread（不是 `/task` 開的）沒有任何辦法綁定專案；已經綁定專案的 thread 也沒辦法換到另一個專案，只能靠 `/task` 重新開一個新 topic。跟現有的 `/agent <名稱>`（切換 agent、保留專案綁定）正好互補：需要一個對稱的指令來切換專案、保留 agent 綁定。

## What Changes

- 新增 `/project switch <名稱>` 指令：把目前 `(chat_id, thread_id)` 的 session 綁到名稱對應的已註冊專案，強制重建 session（跟 `/agent` 一樣關閉現有再開新的），保留這個 thread 原本的 agent 綁定。任何已知的 `(chat_id, thread_id)` 都能用，不限 `/task` 開的 topic，也包含一般對話（`thread_id` 為空）。
- `<名稱>` 是保留字 `none`（大小寫不拘）時，清除專案綁定，cwd 退回 telebrain 工作目錄。
- `<名稱>` 不是 `none` 且未比對到任何已註冊、`enabled` 的專案時，確定性拒絕（`commands.py` 解析層驗證，比照 `/task --agent`／`/agent` 現有模式），不重建、不動現有 session。
- 重建後的 session 依 `session-system-prompt` 既有機制,重新收到新專案的 `system_prompt`（若有）與這個 thread 自己的 `sessions.system_prompt`（若有）。

## Non-Goals

- 不新增「查詢目前綁定哪個專案」的指令；沿用現有 `/project list` 或使用者自行記憶。
- 不影響 `/task` 本身的專案抽取邏輯（`extract_task()`），那條路徑維持不變。
- 不允許同時切換專案與 agent（一次指令只做一件事）；要兩者都換就分兩次下指令。
- 不驗證新專案的 `writable` 是否適合目前這個 thread 正在做的事；沿用現有 `_gate_for()` 的既有判斷。

## Capabilities

### New Capabilities

- `switch-project`: `/project switch <名稱>` 在既有 `(chat_id, thread_id)` 上綁定或清除專案並重建 session，保留 agent 綁定，行為對稱於既有的 `switch-agent`。

## Impact

- Affected specs: switch-project
- Affected code:
  - Modified:
    - src/telebrain/commands.py
    - src/telebrain/brain.py
    - src/telebrain/__main__.py
