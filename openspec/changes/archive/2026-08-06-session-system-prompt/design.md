## Context

`sessions` 表現在有 `project_id`、`agent` 兩個「thread 綁定資訊」欄位；`projects` 表有 `writable`。兩者都是在 `Brain._ensure_slot()` 開新／resume session 時被讀出來決定 cwd、backend、model、effort。目前唯一會送進 agent 的「額外指示」是 `_briefing()`——寫死的一段開場白，只在一般對話（`thread_id is None`）第一次開新 session（`is_new` 為真）時送一次；`/task` 開的 topic、`switch_agent()` 重建的 session 都不送。

`_ensure_slot()` 內部已經有 `is_new` 這個旗標，標示這次是不是真的建立了新的底層 ACP session（resume 成功則 `is_new=False`）——這正是「要不要重送」的判斷依據，跟 resume 成功時對話歷史已經在底層 process 裡、不需要重送任何東西的既有邏輯一致。

專案讀寫分屬兩條連線：`projects` 表的寫入（`/project` 系列指令）走 `projects.py` 對 `self._projects_con` 的原始 SQL；`Brain`／`Store`（`db/store.py`）只讀 `projects` 表，用來決定 cwd／writable／抽取候選清單。`sessions` 表則完全由 `Store` 讀寫（`db/store.py` 的 `upsert_session`／`get_session`）。

寫這份 design 時另外發現一個既有缺口：`Brain.reload_session()`（`/reset`）目前先 `store.delete_session()` 整筆刪掉，才呼叫 `_ensure_slot()`，導致 `_ensure_slot()` 裡查到的 `recorded` 一定是 `None`——`/task` 綁定的 `project_id` 在 `/reset` 之後會遺失，cwd 退回 `self._workdir`。這個修正一併納入本次變更，否則新增的 `sessions.system_prompt` 會繼承同一個問題。

## Goals / Non-Goals

**Goals:**

- `projects` 表新增 `system_prompt`（可空），`/project system <名稱> <文字>` 設定／清除。
- `sessions` 表新增 `system_prompt`（可空），`/system <文字>` 設定／清除目前 `(chat_id, thread_id)` 的值；沒有 session 就先開一條（一般對話語意，`self._workdir`）。
- 任何一次「真的建立新底層 ACP session」（`_ensure_slot()` 裡 `is_new` 為真、`switch_agent()` 的重建）都依序送出：該 session 對應專案的 `system_prompt`（若有）、該 thread 自己的 `sessions.system_prompt`（若有），各自一輪獨立、靜默丟棄回應的 `prompt()`，順序在既有 `_briefing()`（若適用）之前。
- `/reset`（`reload_session()`）保留原本的 `project_id`／`agent`／`system_prompt`，重開後的新 session 仍然綁定同一個專案、同一個 agent，且會重新收到這三層系統資訊（因為底層 process 全新、對話歷史已經清空）。

**Non-Goals:**

- `/project system` 不會推播給已經活著的 session；跟現有 `/project writable` 一樣，只影響之後才建立的新底層 session（使用者要更新現有 thread，自己打 `/system` 或 `/reset`）。
- 不限制 `system_prompt` 的長度或格式，不做內容審查。
- 不新增「查詢目前 system prompt 是什麼」的指令；`/project list` 之後若要顯示可以是後續工作，這次只加「設定」。
- 抽取用的一次性 `extract_task()` PLAN session 不受影響，不送任何 system prompt（它本來就跟長期 session 無關）。

## Decisions

### `_ensure_slot()` 在 `is_new` 為真時，依序送出專案預設與 thread 自己的 system prompt，放在既有 `_briefing()` 之前

`_ensure_slot()` 已經用 `effective`（決定 cwd 的 `Project | None`）與 `recorded`（`store.get_session()` 回傳的舊紀錄）算出這次要用的 cwd／backend／agent。新增邏輯：`is_new` 為真時，依序組出 `[effective.system_prompt if effective else None, recorded.system_prompt if recorded else None]`，過濾掉 `None`／空字串後,對每一段呼叫一次 `await session.prompt(text)`（跟 `_briefing()` 一樣不接呼叫端、不轉發、不記進 `stream_buf`），再才送既有的 `_briefing()`（若 `thread_id is None`）。`switch_agent()` 因為也是無條件重建新 session,套用同一段邏輯（目前它只在 `thread_id is None` 時送 `_briefing()`,新增的兩層系統資訊改成無條件送,跟 `_ensure_slot()` 一致）。

替代方案：把兩層 system prompt 併進 `_briefing()` 字串裡一起送。捨棄原因：`_briefing()` 現在只在一般對話開新時送,`/task` topic 完全不送;system prompt 必須在「任何」thread 的新 session 上都能送,兩者觸發條件不同,合併會把 `/task` topic 的行為綁死到 briefing 的既有條件上。

### `sessions.system_prompt` 用獨立的 `Store.set_session_system_prompt()` 更新,不經過 `upsert_session()`

`/system <文字>` 的流程是：先確保 session 活著（可能觸發 `_ensure_slot()` 開一條新的）,再把新文字寫進 `sessions.system_prompt`,最後額外送一輪。這個「只更新 `system_prompt` 一個欄位」的動作跟 `upsert_session()` 現有「整筆覆蓋 `acp_session_id`／`agent`／`project_id`」的語意不同——如果借用 `upsert_session()`,呼叫端要先讀出其他四個欄位的現值才能填滿參數,徒增耦合。新增 `Store.set_session_system_prompt(chat_id, thread_id, text: str | None) -> None`,只 `UPDATE sessions SET system_prompt = ?`,空字串正規化成 `NULL`。

替代方案：`upsert_session()` 新增 `system_prompt` 參數,呼叫端每次都要帶。捨棄原因：`_ensure_slot()` 內部呼叫 `upsert_session()` 的地方本來就不知道「使用者剛剛想不想順便改 system_prompt」——那是 `/system` 指令專屬的動作,跟開/resume session 的既有生命週期分開會更清楚。`upsert_session()` 本身仍然要新增 `system_prompt` 參數（`_ensure_slot()` 寫回時要保留 `recorded.system_prompt if recorded else None`,跟現在 `project_id` 的寫法一致）,只是「使用者主動設定新值」這個動作不走這條路。

### `/project system <名稱> <文字>` 沿用 `projects.py` 既有的 `set_writable()` 模式

`projects.py` 新增 `set_system_prompt(con, name: str, text: str) -> str`,跟 `set_writable()` 一樣先 `UPDATE ... WHERE lower(name) = lower(?)`,`rowcount == 0` 時 raise `ProjectError`;空字串寫入 `NULL`（清除）,非空字串正常寫入。`commands.py` 的 `_project()` 新增 `action == "system"` 分支,語法 `/project system <名稱> <文字...>`（文字可含空白,取 `rest[1:]` 全部 join,不像 `writable` 只接受兩個 token）。

替代方案：允許空文字直接省略（`/project system <名稱>` 也算清除）。捨棄原因：跟 `/project writable <名稱> on|off` 要求明確第二個參數的風格不一致，容易誤觸；沿用「有帶文字就設定、帶空字串引號 `""` 才清除」比較不會誤刪。

### 修正 `/reset`：`reload_session()` 在 `delete_session()` 之前先讀出舊紀錄,重開時原樣傳回

`reload_session()` 目前流程：取消進行中的輪次 → `_close_slot()` → `store.delete_session()` → `_ensure_slot()`（不帶任何參數）。改成：在 `delete_session()` 之前先呼叫 `store.get_session(chat_id, thread_id)` 存一份 `old`；`delete_session()` 之後呼叫 `_ensure_slot()` 時,若 `old` 存在且 `old.project_id` 不是 `None`,額外查 `store.get_project(old.project_id)` 傳進 `project=`；`agent_name=old.agent if old is not None else None`。`system_prompt` 不需要額外傳,因為新流程下 `_ensure_slot()` 內部的 `recorded` 這次確實會是 `None`（已經被刪了）——所以 `reload_session()` 改成不再無條件 `delete_session()`,而是只有在 `_close_slot()` 之後、`_ensure_slot()` 呼叫失敗時才需要清行;正常路徑讓 `_ensure_slot()` 自然覆寫既有那筆（`upsert_session()` 本來就是 upsert,`recorded` 不刪也能被新 session 覆蓋）。

替代方案：維持刪除,但 `_ensure_slot()` 呼叫時手動把 `old` 的 `project`／`agent_name`／`system_prompt` 三個值都當參數傳進去。捨棄原因：`_ensure_slot()` 目前只接受 `project`／`agent_name` 兩個可覆寫參數,沒有 `system_prompt` 的對應參數（`system_prompt` 是從 `recorded` 表自動讀出、不是外部指定的）;不刪除、讓 `_ensure_slot()` 走它原本讀 `recorded` 的路徑,三個欄位都自動保留,不用新增第三個參數,改動範圍更小。

## Implementation Contract

**行為（使用者可觀察）：**

- `/project system crm-tool 這個專案是 CRM 工具，改動前先看 CHANGELOG.md`：回覆確認已設定；之後任何新開給 `crm-tool` 的 session（`/task` 比對到它、或該 thread 因 resume 失敗重開）第一輪都會先收到這段文字（使用者看不到 agent 對這輪的回應）。
- `/project system crm-tool ""`：清除該專案的預設 system prompt。
- 使用者在一個已經開著的 `/task` topic 裡打 `/system 這次先不要動 migration`：立刻更新 `sessions.system_prompt`，並馬上送一輪到目前活著的 session（使用者看不到 agent 對這輪的回應，但 `/system` 指令本身有一則確認回覆，如「system prompt 已更新」）。
- 使用者在還沒發過任何訊息的一般對話裡打 `/system <文字>`：先用一般對話規則（`cwd=self._workdir`）開一條新 session，再送出這段文字。
- 同一個 thread 再打一次 `/system <新文字>`：`sessions.system_prompt` 被覆蓋成新文字（不是累加），立刻送新的一輪到現有 session。
- `/system`（不帶文字）：清除該 thread 的 `sessions.system_prompt`；不送任何 `prompt()`（沒有內容可送）。
- 這個 thread 之後因為 resume 失敗而重開一條新底層 session：新 session 依序重新收到專案預設（若仍有）與 `sessions.system_prompt`（清除過就不會再收到）。
- `/reset`：重開後的新 session 仍然綁定同一個 project／agent，並依序重新收到專案預設與 `sessions.system_prompt`（連同既有的 `_briefing()`，若是一般對話）。

**介面／資料形狀：**

- `projects` 表新增欄位 `system_prompt TEXT`（可空，預設 `NULL`）。
- `sessions` 表新增欄位 `system_prompt TEXT`（可空，預設 `NULL`）。
- `db/store.py` 的 `Project`、`SessionRecord` dataclass 各新增欄位 `system_prompt: str | None`；`get_project()`／`find_project()`／`get_session()` 的 SELECT 加上該欄位。
- `Store.upsert_session()` 新增可選參數 `system_prompt: str | None`（`_ensure_slot()` 呼叫時傳 `recorded.system_prompt if recorded else None`，維持既有值不被覆蓋）。
- 新增 `Store.set_session_system_prompt(chat_id: str, thread_id: str | None, text: str | None) -> None`：只更新該欄位，不動其他欄位；`text` 為空字串或 `None` 一律存 `NULL`。
- `projects.py` 新增 `set_system_prompt(con: sqlite3.Connection, name: str, text: str) -> str`：`text` 為空字串清除，否則設定；名稱查無時 raise `ProjectError`。
- `commands.py` 的 `_project()` 新增 `action == "system"` 分支；`USAGE`／`/project` 說明文字加上這個子指令。
- `commands.py` 新增 `take_system(text: str) -> str | Literal["usage"] | None`：辨識 `/system [文字]`；`None` 表示不是這個指令；空文字時回傳空字串（代表清除）；非空文字原樣回傳（trim 過）；沒有格式錯誤的情況，不會回傳 `"usage"`（保留這個型別是為了跟其他 `take_*` 函式一致，即使目前用不到）。
- `Brain._ensure_slot()`、`Brain.switch_agent()` 內部新增「送出專案預設與 recorded system_prompt」的共用邏輯（例如抽成 `_send_system_prompts(session, effective_project, recorded)` 私有 helper），在既有 `_briefing()` 呼叫之前執行，只在 `is_new` 為真（或 `switch_agent()` 的無條件重建路徑）時跑。
- 新增 `Brain.set_system_prompt(chat_id: str, thread_id: str | None, text: str) -> str`：呼叫 `_ensure_slot()` 確保 session 存在、`Store.set_session_system_prompt()` 寫入、非空文字時額外 `await slot.session.prompt(text)`（丟棄回應），回傳確認文字給 `__main__.py` 當指令回覆。
- `Brain.reload_session()` 改成：`_close_slot()` 之後不再呼叫 `store.delete_session()`；直接呼叫 `_ensure_slot(chat_id, thread_id)`（不帶 `project`／`agent_name`，讓它從既有 `recorded` 自然讀出）。

**失敗模式：**

- `/project system <名稱> <文字>`，`<名稱>` 查無：`ProjectError`，`commands.run()` 既有的 `except ProjectError` 分支回錯誤文字，不影響任何 session。
- `/system <文字>` 觸發的 `_ensure_slot()` 若因為 backend 開 session 失敗而拋例外：整個 `/system` 呼叫失敗，回覆錯誤訊息，`sessions.system_prompt` 不寫入（維持舊值）。
- 額外送出的 system prompt 那一輪 `prompt()` 若拋例外或逾時：沿用既有 `_ensure_slot()`／`switch_agent()` 對其他既有輔助呼叫（例如 `_briefing()`）沒有專門 try/except 的現況——這輪呼叫失敗會讓整個「開 session」呼叫鏈往外拋例外，跟 `_briefing()` 現在的失敗行為一致，不特別加保護。

**驗收標準：**

- 單元測試：`Store.set_session_system_prompt()` 能正確寫入／清除，`get_session()` 讀回的 `SessionRecord.system_prompt` 符合預期。
- 單元測試：`projects.set_system_prompt()` 對存在／不存在的專案名稱行為符合預期，`Store.get_project()`／`find_project()` 讀回的 `system_prompt` 符合預期。
- 單元測試：`commands.take_system()`／`_project()` 的 `action == "system"` 分支對「有文字」「空文字」「查無專案」三種輸入的回傳／行為。
- 單元測試：`_ensure_slot()` 在 `is_new=True` 時，若 `effective.system_prompt`／`recorded.system_prompt` 有值，`session.prompt()` 依序被呼叫對應次數與內容；`is_new=False`（resume 成功）時完全不呼叫。
- 單元測試：`switch_agent()` 重建的 session 也會收到同一套注入邏輯。
- 單元測試：`Brain.set_system_prompt()` 在「thread 已有 session」「thread 還沒有 session」兩種情境下，都能確保 session 存在、寫入 DB、送出新一輪；空文字時只清除、不送 `prompt()`。
- 單元測試：`reload_session()` 重開後的 `_ensure_slot()` 呼叫，`project_id`／`agent`／`system_prompt` 三者都跟重開前一致（斷言 `upsert_session()` 收到的值、或新 session 的 cwd／backend 符合舊值）。

**範圍邊界：**

- 範圍內：`projects.system_prompt`／`sessions.system_prompt` 欄位、`/project system`、`/system` 兩個指令、`_ensure_slot()`／`switch_agent()` 的注入邏輯、`/reset` 保留 project／agent／system_prompt 的修正。
- 範圍外：`/project list` 顯示 system_prompt 內容、`scheduler.py`（排程執行的 session 不受影響）、`_briefing()` 本身文字內容、`extract_task()` 的一次性抽取 session。

## Risks / Trade-offs

- [`_ensure_slot()`／`switch_agent()` 現在要多送 0～2 輪額外的 `prompt()`，每次真的開新底層 session 都會變慢] → 這些輪次本來就跟 `_briefing()` 現有的額外一輪同等級，使用者本來就要等新 session 開完；沒有新增等待邏輯之外的架構複雜度。
- [`/reset` 改成不刪除舊的 `sessions` 列，若 `_ensure_slot()` 中途失敗（例如 backend 開不了），舊資料仍然留著、跟現在「刪除後失敗會導致完全沒有紀錄」的行為不同] → 這其實更安全：`_ensure_slot()` 內部本來就是用 `INSERT ... ON CONFLICT DO UPDATE` 的 upsert 語意覆蓋，只有真的成功開出新 session 才會寫入新值；開失敗時舊紀錄還在，使用者下次觸發訊息時仍能被動 resume 回舊 session，比「刪光光」更不容易憑空遺失綁定。
- [使用者忘記自己設過 `/system`，之後很久才發現行為跟預期不同] → 超出本次範圍；查詢指令留待後續需要時再加。

## Migration Plan

需要一次 schema 遷移：`projects` 與 `sessions` 兩張表各新增一個可空欄位（`ALTER TABLE ... ADD COLUMN system_prompt TEXT`），對既有資料沒有破壞性影響（舊資料該欄位一律是 `NULL`，等同「沒有設定」）。純程式行為變更隨版本部署即生效；不需要 feature flag，`/system`／`/project system` 不使用就完全不影響現有行為。
