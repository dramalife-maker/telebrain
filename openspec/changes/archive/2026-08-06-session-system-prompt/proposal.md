## Why

有時候需要塞一些額外資料或指示給某條 session（不管是一般對話還是 `/task` 開的 topic），現在完全沒有管道——`_briefing()` 是唯一一段開場白，寫死、不可調整，而且只在一般對話開新 session 時送一次。使用者想要一個可以按專案設定預設值、也能針對單一 thread 隨時覆蓋的機制。

## What Changes

- `projects` 表新增可空的 `system_prompt` 欄位；新增 `/project system <名稱> <文字>` 子指令設定/更新（空文字清除），解析與回覆風格比照既有的 `/project writable <名稱> on|off`。
- `sessions` 表新增可空的 `system_prompt` 欄位；新增 `/system <文字>` 指令，對目前 `(chat_id, thread_id)` 設定/更新它（覆蓋，不累加；空文字清除）。`/system` 可以在任何已知 session 上用，不限 `/task` 開的 topic；若目前 `(chat_id, thread_id)` 還沒有 session，順便開一條（cwd 依一般對話規則決定）。設定後立刻把新文字當一輪獨立的 `prompt()` 送進現有／剛開好的 session。
- 任何一次「真的建立新底層 agent process」的時機——第一次開 session，或 resume 失敗回退開新 session——系統依序送出：該 session 對應專案的 `system_prompt`（若有比對到專案且該專案有設）、以及該 thread 自己的 `sessions.system_prompt`（若有），各自一輪獨立的 `prompt()`；兩者疊加，不互相取代。成功 resume 的既有底層 process 不重送，因為對話歷史裡已經有了。
- `/task` 指令本身不新增 `--system` flag；要設定 thread 專屬的 system prompt，在新 topic 開好之後用 `/system` 補一則。
- 一併修正既有缺口：`/reset`（`reload_session()`）目前會先整筆刪除 `sessions` 該筆紀錄才重開，導致 `project_id` 在 `/reset` 之後遺失、cwd 退回 telebrain 工作目錄。改成重開時保留原本的 `project_id`／`agent`，新的 `system_prompt` 機制才不會繼承同一個問題。

## Capabilities

### New Capabilities

- `session-system-prompt`: `/project system` 設定專案預設 system prompt、`/system` 設定 thread 專屬 system prompt，兩者在建立新底層 session 時依序送出。

### Modified Capabilities

- `brain-session-reload`: `/reset` 重開 session 後，保留原本綁定的 `project_id`／`agent`（連同新增的 `system_prompt`），不再退回 telebrain 工作目錄或預設 agent。

## Impact

- Affected specs: session-system-prompt, brain-session-reload
- Affected code:
  - Modified:
    - src/telebrain/db/schema.sql
    - src/telebrain/db/store.py
    - src/telebrain/projects.py
    - src/telebrain/commands.py
    - src/telebrain/brain.py
    - src/telebrain/__main__.py
