## Why

目前 `/task` 只會在下指令的群組開一個新 topic 並登記一條 session，cwd 固定是 telebrain 自己的空工作目錄，使用者必須自己再打字告訴 agent 要去哪個專案、做什麼。但使用者實際的用法是像「到 crm-tool 專案中，執行 crm 更新流程」這種一句話——裡面已經帶了專案指示和任務內容，卻沒有被利用。`sessions` 表雖然早就有 `project_id` 欄位、`projects` 表也早就有 `aliases` 欄位，但兩者都沒有實際被 `/task` 使用。

## What Changes

- `/task <說明>` 在開新 topic 前，先用大腦自己的 backend 開一個一次性、`PLAN` 模式（不執行工具）的 session，把 `projects` 表目前註冊的名稱／描述清單連同使用者輸入送進去，一次抽取「比對到的專案名稱（可為空）」與「濃縮後的 topic 標題」。
- 比對到已註冊專案時：新開的 topic session 的 cwd 改用該專案的 `path`，並把 `project_id` 一併寫進 `sessions` 表；之後這個 thread 被動 resume 時，也改成依 `sessions.project_id` 查回專案路徑決定 cwd，不再固定用 telebrain 的工作目錄。
- 比對不到（LLM 沒回專案、回傳的名稱在 `projects` 表裡查無、或抽取呼叫本身失敗）：完全回退現有行為——topic 照樣開、cwd 用 telebrain 工作目錄、`project_id` 為空，不中斷、不回錯誤訊息。
- 新增「thread 對應到專案時的 writable 審查」：目前 `Brain._gate` 只有 MCP 白名單與全域 bypass 兩層，完全不看 session 對應哪個專案、該專案是否 `writable`。改為在專案已知的 thread 上，非白名單、非 MCP 的動作改走 `permissions.py` 既有的 `decide()`（`Trigger.CHAT`），套用該專案的 `writable` 旗標；沒有對應專案的 thread（含一般對話）維持現有的 `_gate` 邏輯不變。
- `/task` 開好新 topic 後，不再只回「已開新 topic」就結束——把使用者輸入的原句完整當第一則訊息送進新 session 執行，執行結果（串流收集後的回覆）貼回新開的 topic；原群組收到的 `/task` 回覆只確認 topic 已建立。

## Capabilities

### New Capabilities

- `task-project-routing`: `/task` 指令從自由文字中比對已註冊專案、決定新 session 的 cwd 與 writable 權限、並自動執行使用者輸入的任務描述。

### Modified Capabilities

(none)

## Impact

- Affected specs: task-project-routing
- Affected code:
  - Modified:
    - src/telebrain/brain.py
    - src/telebrain/__main__.py
