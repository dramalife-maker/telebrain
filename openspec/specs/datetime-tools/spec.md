# datetime-tools Specification

## Purpose

讓大腦與排程 agent 能可靠地查詢目前時間、換算時區、以日曆語意加減日期時間，不用靠模型自行心算（容易在跨時區或相對時間換算時算錯）。設計參考 [abhi12299/date-time-tools](https://github.com/abhi12299/date-time-tools) 這個開源 MCP server 的工具集，但改用專案既有慣例的 24 小時制日期時間格式與 Rust 依賴。

## Rust 對應

三個內建 MCP tool（`datetime_now`／`datetime_convert`／`datetime_add`）都實作在 `src/mcp/tools.rs`，共用 `DATETIME_FORMAT`／`EXAMPLE_DATETIME` 常數；時區解析與換算用專案既有依賴 `chrono` + `chrono-tz`（`src/schedules.rs` 的 cron 運算也用同一組時區函式庫），未引入新套件。三個工具名稱併入 `TOOL_NAMES` 常數陣列，因此 `src/brain.rs`／`src/scheduler.rs` 既有的 MCP 權限白名單機制自動涵蓋，不需要另外的白名單入口。

## Requirements

### Requirement: datetime_now returns the configured timezone's current time

The `datetime_now` MCP tool SHALL take no parameters and SHALL return the current date-time formatted as `YYYY-MM-DD HH:MM:SS`, the full English weekday name, and the IANA timezone name configured in `config.timezone`. The tool SHALL NOT return UTC time as the primary value.

#### Scenario: Current time reflects the configured timezone, not UTC

- **WHEN** a caller invokes `datetime_now` and `config.timezone` is `Asia/Taipei`
- **THEN** the returned string contains `Asia/Taipei` and a date-time value equal to the current UTC instant shifted by the `Asia/Taipei` offset, not the raw UTC value

#### Scenario: Configured timezone fails to parse

- **WHEN** a caller invokes `datetime_now` and `config.timezone` is not a value `chrono_tz::Tz` can parse
- **THEN** the tool SHALL return an error string naming the unparseable timezone and SHALL NOT panic


<!-- @trace
source: add-datetime-mcp-tools
updated: 2026-08-25
code:
  - src/mcp/tools.rs
-->

---
### Requirement: datetime_convert converts a date-time string between IANA timezones

The `datetime_convert` MCP tool SHALL accept `date_time` (a string formatted as `YYYY-MM-DD HH:MM:SS`), `from_zone`, and `to_zone` (IANA timezone identifiers). The tool SHALL interpret `date_time` as wall-clock time in `from_zone`, convert it to the equivalent wall-clock time in `to_zone`, and return the converted date-time formatted as `YYYY-MM-DD HH:MM:SS` together with the full English weekday name and `to_zone`'s name. Conversion SHALL correctly carry a change of calendar date across the UTC offset boundary in either direction (`from_zone` ahead of or behind `to_zone`).

#### Scenario: Converting across a date-line-crossing offset

- **WHEN** a caller converts `2026-01-01 00:00:00` from `Asia/Taipei` (UTC+8) to `UTC`
- **THEN** the tool returns `2025-12-31 16:00:00` with weekday `Wednesday` and zone `UTC`

##### Example: second-level boundary around the offset crossing

| date_time | from_zone | to_zone | Expected date-time |
| --- | --- | --- | --- |
| 2026-01-01 07:59:59 | Asia/Taipei | UTC | 2025-12-31 23:59:59 |
| 2026-01-01 08:00:00 | Asia/Taipei | UTC | 2026-01-01 00:00:00 |
| 2025-12-31 16:00:00 | UTC | Asia/Taipei | 2026-01-01 00:00:00 |

#### Scenario: Unparseable IANA timezone

- **WHEN** a caller supplies a `from_zone` or `to_zone` that is not a valid IANA timezone identifier
- **THEN** the tool SHALL return an error string naming the invalid zone and SHALL NOT perform any conversion

#### Scenario: Date-time string does not match the required format

- **WHEN** a caller supplies a `date_time` value that does not parse as `YYYY-MM-DD HH:MM:SS`
- **THEN** the tool SHALL return an error string stating the required format and an example value

#### Scenario: Wall-clock time does not exist in from_zone (DST spring-forward gap)

- **WHEN** `date_time` interpreted in `from_zone` falls inside a DST gap where that local wall-clock time never occurs
- **THEN** the tool SHALL return an error string explaining the date-time does not exist in that timezone, referencing daylight-saving-time transitions


<!-- @trace
source: add-datetime-mcp-tools
updated: 2026-08-25
code:
  - src/mcp/tools.rs
-->

---
### Requirement: datetime_add mutates a date-time string with calendar-aware arithmetic

The `datetime_add` MCP tool SHALL accept `date_time` (formatted as `YYYY-MM-DD HH:MM:SS`) and optional signed integer fields `days`, `hours`, `minutes`, `months`, `years`, each defaulting to zero when omitted. The tool SHALL first apply `years` and `months` combined as calendar-month arithmetic (clamping the day-of-month to the last valid day of the resulting month when the original day does not exist there), and SHALL then apply `days`, `hours`, `minutes` as a fixed duration offset. The tool SHALL return the resulting date-time formatted as `YYYY-MM-DD HH:MM:SS` with no additional text on success.

#### Scenario: Combined month and time-of-day adjustment with day clamping

- **WHEN** a caller applies `months: 1, hours: 2, minutes: -30` to `2026-01-31 10:00:00`
- **THEN** the tool returns `2026-02-28 11:30:00` (January 31 plus one month clamps to February's last day, then the duration is applied)

#### Scenario: Negative years and months combine before duration fields

- **WHEN** a caller applies both `years` and `months` with opposite signs alongside `days`/`hours`/`minutes`
- **THEN** the tool SHALL compute the net month offset as `years * 12 + months` before applying it, then apply the duration fields on top of the resulting date-time

#### Scenario: Date-time string does not match the required format

- **WHEN** a caller supplies a `date_time` value that does not parse as `YYYY-MM-DD HH:MM:SS`
- **THEN** the tool SHALL return an error string stating the required format and an example value, and SHALL NOT apply any adjustment

#### Scenario: Resulting date-time is out of the representable range

- **WHEN** the requested adjustment would move the date-time outside the range `chrono` can represent
- **THEN** the tool SHALL return an error string stating the result is out of range and SHALL NOT panic


<!-- @trace
source: add-datetime-mcp-tools
updated: 2026-08-25
code:
  - src/mcp/tools.rs
-->

---
### Requirement: datetime tools are registered in the builtin MCP tool whitelist

`datetime_now`, `datetime_convert`, and `datetime_add` SHALL be present in the `TOOL_NAMES` constant in `src/mcp/tools.rs`, so that the brain's and scheduler's MCP permission whitelist logic (`src/brain.rs`, `src/scheduler.rs`) grants them the same way as other builtin tools without additional per-tool wiring.

#### Scenario: New tools inherit the existing permission-whitelist mechanism

- **WHEN** `TOOL_NAMES` includes `datetime_now`, `datetime_convert`, and `datetime_add`
- **THEN** `permission_titles` produces the same title variants for these tools as for any other entry in `TOOL_NAMES`, and no separate whitelist entry point is required

<!-- @trace
source: add-datetime-mcp-tools
updated: 2026-08-25
code:
  - src/mcp/tools.rs
-->