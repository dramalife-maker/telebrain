## 1. 排程摘要顯示 prompt

- [x] 1.1 `_schedule_line()`（`mcp/tools.py:495-512`）改為接受一個「是否截斷 prompt」的參數（例如 `truncate: bool`），並在輸出字串加上 `prompt` 內容：`truncate=False` 時輸出完整 `prompt`；`truncate=True` 時輸出前 60 字元，超過時接刪節號、不超過時原樣輸出不加刪節號；對應需求 "Schedule summaries include the prompt content" 的四個 scenario。驗證：新增單元測試分別針對 `prompt` 長度 40、60、61、200 字元四種情況呼叫帶 `truncate=True` 的 `_schedule_line()`，斷言輸出符合 spec 的截斷表格；另外針對 `truncate=False` 斷言輸出包含完整未截斷的 `prompt`。
- [x] 1.2 `schedule_add`／`schedule_edit` 的回覆呼叫 `_schedule_line(..., truncate=False)`；對應需求 "Creating a schedule echoes the full prompt"、"Editing a schedule echoes the full current prompt"。驗證：`tests/test_mcp_tools.py` 新增/更新案例，建立與修改排程後斷言回覆文字包含傳入的完整 `prompt` 字串。
- [x] 1.3 `schedule_list` 對每筆排程呼叫 `_schedule_line(..., truncate=True)`；對應需求 "Listing schedules truncates a long prompt"、"Listing schedules shows a short prompt in full"。驗證：`tests/test_mcp_tools.py` 新增案例，建立一筆 `prompt` 超過 60 字元與一筆不超過 60 字元的排程，呼叫 `schedule_list` 後分別斷言截斷／未截斷的輸出符合預期。
