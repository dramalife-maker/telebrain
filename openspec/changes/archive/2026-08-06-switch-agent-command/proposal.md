## Why

`/task --agent` 只能在開新 topic 時指定 agent；topic（或一般對話）開好之後若想換 backend，目前只能 `/reset`，但 `reload_session` 會刪除 `sessions` 列再建，連帶清掉 `project_id`，而且重建後仍用列裡舊的／預設 agent，無法選新名稱。

## What Changes

- 新增指令 `/agent <名稱>`：對**目前**訊息所在的 `(chat_id, thread_id)`（`thread_id=None` 的一般對話也可）切換成指定、已啟用的 agent，並重建該 slot 的 ACP session。
- 切換時寫入 `sessions.agent`，**保留**既有 `project_id`（cwd／writable 綁定不變）。
- `<名稱>` 不在 `config.enabled_agents()` 時回 usage（列出可用 agent），不關、不重建 session。
- 忙碌中比照 `/reset`：先 `cancel` 再切換。

## Capabilities

### New Capabilities

- `switch-agent`: 以 `/agent <名稱>` 切換目前 chat/thread 的 agent 並重建 session，同時保留專案綁定。

### Modified Capabilities

(none)

## Impact

- Affected specs: switch-agent
- Affected code:
  - Modified:
    - src/telebrain/commands.py
    - src/telebrain/brain.py
    - src/telebrain/__main__.py
    - tests/test_commands.py
    - tests/test_brain.py
