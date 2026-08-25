## Why

大腦與排程 agent 目前沒有可靠的方式取得「現在幾點」或做時區換算/日期加減——只能靠模型自行心算，容易在跨時區（例如使用者在 UTC+8，排程/使用者提到的時間可能是別的時區）或相對時間（「明天」「三小時後」）時算錯。參考 [abhi12299/date-time-tools](https://github.com/abhi12299/date-time-tools) 這個開源 MCP server 的工具設計（`currentDateTimeAndTimezone`、`convertTimezones`、`mutateDate`），在 telebrain 既有的內建 MCP tool 集合裡補上對應的日期時間工具，讓 agent 能查詢目前時間、換算時區、以日曆語意加減日期時間。

## What Changes

- 新增三個內建 MCP tool，掛在既有的 `telebrain` MCP server 上（`src/mcp/tools.rs`）：
  - `datetime_now`：回傳 telebrain 設定時區（`config.timezone`，非 UTC）目前的日期時間與星期。
  - `datetime_convert`：把一個 `YYYY-MM-DD HH:MM:SS` 格式的日期時間字串，從一個 IANA 時區轉換到另一個。
  - `datetime_add`：對一個 `YYYY-MM-DD HH:MM:SS` 格式的日期時間字串加減天／小時／分鐘／月／年（皆可為負數）；月／年用日曆加法（例：1 月 31 日加一個月會落在 2 月最後一天），先套用月／年、再套用天／小時／分鐘。
- 三個工具都併入 `TOOL_NAMES` 常數陣列，因此自動被 `src/brain.rs`／`src/scheduler.rs` 既有的 MCP 權限白名單機制涵蓋，不需要另外改權限邏輯。
- 換算與加減使用專案既有依賴 `chrono` + `chrono-tz`（`src/schedules.rs` 已在用同一組時區函式庫），不引入新套件。

## Non-Goals

- 不提供 cron/排程時間運算（`schedule_add` 的 `next_after` 已有獨立的 cron 邏輯，見 `src/schedules.rs`），這三個工具只處理單次的時區換算與日期加減，不觸碰排程系統。
- 不支援日期時間字串的多種輸入格式（例如 ISO 8601、`YYYY/MM/DD` 等）；固定使用 `YYYY-MM-DD HH:MM:SS` 一種格式，格式不符直接回錯誤文字，不嘗試自動偵測或容錯解析。
- 不新增設定項或環境變數；`datetime_now` 一律使用既有的 `config.timezone`，不接受呼叫端覆寫要用哪個「目前時區」。
- 不處理曆法以外的時間系統（例如農曆、儒略曆）。
- 不引入新的第三方套件，只用專案既有的 `chrono`／`chrono-tz`；因此不採用參考的 date-time-tools repo 那種 12 小時制字串格式（`yyyy-MM-dd hh:mm:ss a`），改用專案既有慣例的 24 小時制格式。

## Impact

- Affected specs: `datetime-tools`（新增）
- Affected code:
  - Modified: `src/mcp/tools.rs`（新增 `datetime_now`／`datetime_convert`／`datetime_add` 三個 `#[tool]` 方法、對應的 request struct、`TOOL_NAMES` 陣列筆數更新、單元測試）
