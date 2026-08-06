## Why

`schedule_list` 為了避免洗版會截斷 `prompt`（最多 60 字），而 `schedule_add`／`schedule_edit` 的完整 `prompt` 只在當次回覆出現。Agent 若稍後要確認或調試某筆既有排程實際會送出什麼內容，目前沒有只讀查詢工具，只能空改再看回覆或直接翻資料庫。

## What Changes

- 新增 MCP 工具 `schedule_get(schedule_id)`：依編號讀取單筆排程，回傳包含完整未截斷 `prompt` 在內的詳細摘要。
- 將 `schedule_get` 註冊進工具名單（`TOOL_NAMES`／MCP surface），與既有 schedule 工具並列。
- 找不到或無效 id 時回傳明確錯誤字串（風格對齊 `schedule_edit`／`schedule_remove`）。

## Non-Goals

- 不改變 `schedule_list` 的截斷規則，也不讓 list 改回完整 `prompt`。
- 不新增批次查詢或多條件搜尋；只支援單一 `schedule_id`。
- 不改變排程儲存／驗證／觸發邏輯；本工具只讀。
- 不新增獨立結構化 JSON 回傳型別——維持與其他 schedule 工具相同的人類可讀字串摘要（可共用 `_schedule_line(..., truncate=False)`）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `schedule-management`: 新增唯讀工具 `schedule_get`，可依 `schedule_id` 取得單筆排程的完整摘要（含未截斷 `prompt`）。

## Impact

- Affected specs: `schedule-management`
- Affected code:
  - Modified: `src/telebrain/mcp/tools.py`（新增 `schedule_get`、更新 `TOOL_NAMES`）
  - Modified: `tests/test_mcp_tools.py`（工具名單與行為案例）
