## 1. 新增 schedule_get 工具

- [x] 1.1 在 `Tools` 新增 `schedule_get(schedule_id: int) -> str`，並把它加入 `TOOL_NAMES`（以及任何同步維護的 MCP 工具名單），使 agent 可呼叫；行為對應需求 "Caller can fetch one schedule by id"：用既有 `UserDataStore.get_schedule` 讀取，找到則回傳 `_schedule_line(row, truncate=False)`（完整未截斷 `prompt`），找不到則回傳含該 id 的錯誤字串（風格對齊 `schedule_edit`／`schedule_remove`）。驗證：`tests/test_mcp_tools.py` 更新表面測試斷言 `schedule_get` 出現在已註冊工具名單；新增案例建立一筆 `prompt` 長度超過 60 的排程後呼叫 `schedule_get`，斷言回覆含完整 `prompt` 且不含截斷刪節號；另測不存在的 id 回覆含「錯誤」與該 id。
