## Why

`chat_allowed` 目前只用數字 `chat_id` 標示每一列，操作者在設定頁與記憶列表都只看得到裸露的 ID，容易忘記某個數字對應哪個實際群組。`memories` 表也有同樣的可讀性問題，但它的 `chat_id` 值域受限於已在 `chat_allowed` 中設定過的群組，因此可以重用同一份標籤，不必再開一張對照表。

## What Changes

- `chat_allowed` 新增一個可選的 `label` 欄位，純顯示用途，不參與白名單比對邏輯（`chat_id`／`user_ids`／`thread_ids` 的比對規則不變）。
- 設定頁（`/settings`）的「允許的 Chat」列表每列新增一個「名稱」輸入框，讀寫這個 `label`。
- 桌面記憶列表（desktop list-all）顯示每則記憶時，若該筆記憶的 `chat_id` 命中 `chat_allowed` 中的某一列，附帶顯示該列的 `label`；沒有對應 `label`（未填或找不到對應 chat_id，例如全域記憶或 `chat_id` 不在目前的 `chat_allowed` 中）時維持顯示原本的數字 ID，不阻擋列表渲染。

## Non-Goals

- 不做即時查詢 Telegram `getChat` 取得真正的群組名稱；`label` 是操作者手動填寫的靜態字串，不會隨 Telegram 群組改名自動同步。
- 不改變白名單比對行為、`ChatAccess` 的既有驗證規則，或 `/remember`、MCP 記憶工具的既有範圍規則。
- 不變動 `memories` 表 schema；記憶列表的 `label` 是查詢時（desktop list-all API）用 `chat_id` 對 `chat_allowed.label` 做查找後附加的欄位，不落地到 `memories` 表。

## Capabilities

### Modified Capabilities

- `settings-sqlite-store`: `chat_allowed` 表新增可選 `label TEXT` 欄位，`load`／`save`／`write_unchecked` 需讀寫這個欄位並在存取時保留原值。
- `settings-web-ui`: 設定頁允許的 Chat 列表 UI 新增「名稱」欄位讀寫；desktop 記憶列表 API／頁面顯示時附加對應 `chat_allowed.label`。
- `explicit-long-term-memory`: 「Desktop admin can list and delete any memory」的 list-all 操作輸出新增衍生的 `chat_label` 欄位（由 `chat_id` 查找 `chat_allowed.label` 得出，找不到或為全域記憶時為空）。

## Impact

- Affected specs: `settings-sqlite-store`, `settings-web-ui`, `explicit-long-term-memory`
- Affected code:
  - Modified:
    - `src/db/schema.sql`
    - `src/db/settings.rs`
    - `src/config.rs`
    - `src/settings/page.html`
    - `src/settings/handlers.rs`
    - `src/db/userdata.rs`
    - `config.example.yaml`
