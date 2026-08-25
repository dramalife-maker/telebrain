## 1. 工具實作

- [x] 1.1 在 `src/mcp/tools.rs` 新增 `datetime_now` MCP tool：不接受參數，回傳依 `config.timezone`（非 UTC）換算後的目前日期時間（`YYYY-MM-DD HH:MM:SS`）、完整英文星期名稱、時區名稱字串；`config.timezone` 無法解析時回傳含該時區名稱的錯誤字串而不 panic。行為對應 spec 的「datetime_now returns the configured timezone's current time」需求。驗證：`cargo test --lib mcp::tools::tests::datetime_now_回傳目前時區`。
- [x] 1.2 在 `src/mcp/tools.rs` 新增 `datetime_convert` MCP tool 與 `DatetimeConvertRequest`（`date_time`／`from_zone`／`to_zone`）：把 `date_time` 當成 `from_zone` 的當地時間，換算成 `to_zone` 的當地時間並回傳同樣格式的字串＋星期＋`to_zone` 名稱。行為對應 spec 的「datetime_convert converts a date-time string between IANA timezones」需求。驗證：`cargo test --lib mcp::tools::tests::datetime_convert_台北轉紐約`。
- [x] 1.3 `datetime_convert` 對不合法 IANA 時區、不合法日期時間格式回傳說明性錯誤字串，不進行任何換算。驗證：`cargo test --lib mcp::tools::tests::datetime_convert_不合法時區回錯誤` 與 `cargo test --lib mcp::tools::tests::datetime_convert_不合法格式回錯誤`。
- [x] 1.4 `datetime_convert` 在時區偏移的日期邊界（例如 UTC+8 與 UTC 之間跨日的那一秒）換算日期正確進位或退位，不多算或少算一天。驗證：`cargo test --lib mcp::tools::tests::datetime_convert_台北轉_utc_跨日邊界` 與 `cargo test --lib mcp::tools::tests::datetime_convert_utc_轉台北跨日邊界`。
- [x] 1.5 在 `src/mcp/tools.rs` 新增 `datetime_add` MCP tool 與 `DatetimeAddRequest`（`date_time` 及可省略的 `days`／`hours`／`minutes`／`months`／`years`，皆可為負數）：先用 `years*12+months` 的合併月數做日曆加法（超出當月天數時 clamp 到當月最後一天），再套用 `days`／`hours`／`minutes` 的固定時長偏移，回傳調整後的日期時間字串。行為對應 spec 的「datetime_add mutates a date-time string with calendar-aware arithmetic」需求。驗證：`cargo test --lib mcp::tools::tests::datetime_add_日月年混合`。
- [x] 1.6 `datetime_add` 對不合法日期時間格式回傳說明性錯誤字串且不套用任何調整。驗證：`cargo test --lib mcp::tools::tests::datetime_add_不合法格式回錯誤`。
- [x] 1.7 把 `datetime_now`／`datetime_convert`／`datetime_add` 併入 `TOOL_NAMES` 常數陣列（18 筆改為 21 筆），讓 `src/brain.rs`／`src/scheduler.rs` 既有的 MCP 權限白名單機制自動涵蓋這三個工具，不另外改權限邏輯。行為對應 spec 的「datetime tools are registered in the builtin mcp tool whitelist」需求。驗證：`cargo build --lib` 通過（`TOOL_NAMES: [&str; 21]` 與陣列元素數一致，型別不符會編譯失敗）且既有 `permission_titles_涵蓋各家_cli_的格式`／`qualified_name_格式` 測試仍通過。

## 2. 邊界情境補測

- [x] 2.1 `datetime_convert` 在 `from_zone` 的當地牆鐘時間落在 DST 春季跳點（該時間在該時區實際不存在）時，回傳說明「該時間在該時區不存在、可能落在夏令時間跳點」的錯誤字串，不 panic、不回傳猜測值。行為對應 spec 的「Wall-clock time does not exist in from_zone (DST spring-forward gap)」情境。此行為在初版實作（`LocalResult::None` 分支）已存在，僅缺測試。驗證：`cargo test --lib mcp::tools::tests::datetime_convert_dst_跳點回錯誤`（用 `America/New_York` 2026-03-08 進入夏令時間的跳點時刻）通過。
- [x] 2.2 `datetime_add` 在調整結果超出 `chrono` 可表示範圍時回傳「調整後的日期超出範圍」錯誤字串而不 panic。行為對應 spec 的「Resulting date-time is out of the representable range」情境。此行為在初版實作（`checked_add_months`／`checked_add_signed` 回傳 `None` 的分支）已存在，僅缺測試。驗證：`cargo test --lib mcp::tools::tests::datetime_add_超出範圍回錯誤` 通過。

## 3. 收尾

- [x] 3.1 執行 `/spectra-archive` 把本次 change 存檔，並在 `openspec/specs/datetime-tools/spec.md` 補上「Rust 對應」段落（比照 `openspec/specs/schedule-management/spec.md` 的寫法），指向 `src/mcp/tools.rs` 裡的 `datetime_now`／`datetime_convert`／`datetime_add` 實作。驗證：`openspec/specs/datetime-tools/spec.md` 存在且含有「Rust 對應」標題。
