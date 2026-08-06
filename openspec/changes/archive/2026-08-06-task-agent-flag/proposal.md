## Why

`/task` 目前開新 topic 的 session 一律用 Brain 自己固定的 backend／model／effort，即使 `config.agents` 裡已經有多個可用 agent（例如 `cursor`、`kiro`），使用者也沒有辦法在下 `/task` 指令時指定要用哪一個。`sessions` 表已有 `agent` 欄位，但目前只寫入、從未在 resume 時讀回，永遠假設同一個固定 backend。

## What Changes

- `/task` 新增可選 flag：`/task --agent <名稱> <描述>`，`--agent <名稱>` 只能緊接在 `/task` 之後。`<名稱>` 必須是 `config.agents` 裡 `enabled: true` 的既有 key；不符合時 `commands.py` 回一則 usage 錯誤（附上目前可用 agent 清單）並且不開 topic，判斷完全在指令解析層完成，不進大腦。
- 不帶 `--agent` 時，行為與現在完全一致：用 Brain 預設的 agent（`BrainConfig.agent`）。
- 選定的 agent 決定新 topic session 用哪個 backend（`self._backends[agent_type]`），以及該 session 的 model／effort——改用該 agent 在 `config.agents` 裡自己的 `model`／`effort`，不再套用 `BrainConfig.model`／`BrainConfig.effort`。
- 選定的 agent 名稱持久化進 `sessions.agent`（欄位已存在，這是它第一次真的被讀回使用）。之後這個 thread 被動 resume 時，改成依 `sessions.agent` 查回對應 backend 與其 model／effort 設定，而不是永遠用 Brain 固定的那一個。
- 若 resume 當下，之前記錄的 agent 名稱已經從 `config.agents` 移除或被停用：靜默回退用 Brain 預設 agent，不擋、不錯誤回覆該筆觸發訊息（跟同一個 spec 裡「專案被移除時回退工作目錄」的既有回退風格一致）。
- `/task --agent <名稱> <描述>` 中真正的任務描述（`--agent <名稱>` 之後的文字）才會送進既有的專案抽取與自動執行流程；`--agent <名稱>` 本身不會出現在送進新 session 執行的 prompt 裡。

## Capabilities

### Modified Capabilities

- `task-project-routing`: `/task` 新增 `--agent <名稱>` flag 語法；抽取與自動執行使用的「description」改為扣除 `--agent` flag 後的文字；新 session 的 backend／model／effort 依選定 agent 決定；resume 時依 `sessions.agent` 決定 backend，agent 失效時回退 Brain 預設 agent。

## Impact

- Affected specs: task-project-routing
- Affected code:
  - Modified:
    - src/telebrain/commands.py
    - src/telebrain/brain.py
    - src/telebrain/__main__.py
