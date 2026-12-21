# ai-usage Specification

## Purpose

Stores one usage row per AI turn and shows the owner, in the control panel, how often each job and each schedule calls the AI, how many tokens the backends report, how many tool calls run and how long turns take, over today, the last 7 days and the last 30 days.

## Requirements

### Requirement: Every AI turn is stored as a usage row

Every AI turn that writes an `ai run` log line SHALL also store one row in `ai_runs` when it ends, whether it succeeded, failed or timed out. The row SHALL hold `ended_at` (`+08:00`), `kind`, `agent`, `model`, `effort`, `duration_ms`, `ok`, `tool_calls`, and `input_tokens`, `output_tokens`, `cache_read_tokens` and `cache_write_tokens` as reported by the backend, each NULL when the backend did not report it. The row SHALL NOT hold prompt text, answer text, session ids, chat ids, message content or error text. A failure to store the row SHALL write one Warn log line `ai run not stored` and SHALL NOT change the turn's result or error. The row SHALL be stored even when the caller's context was cancelled. The row SHALL be written in the background, so a slow or locked database SHALL NOT delay the turn's result; at most 256 rows SHALL wait to be written, a row that does not fit SHALL be dropped with the same Warn line, and the rows still waiting at shutdown SHALL be written before the database closes. The `ai run` log line SHALL be written as before.

#### Scenario: Successful turn is stored

- **WHEN** a heartbeat turn on `claude-code` succeeds after 12 seconds with 3 tool calls and reported tokens
- **THEN** `ai_runs` gains one row with `kind` `heartbeat`, `agent` `claude-code`, `duration_ms` about 12000, `ok` 1, `tool_calls` 3 and the reported token counts

#### Scenario: Timed-out turn is stored

- **WHEN** a digest classification turn times out
- **THEN** `ai_runs` gains one row with `kind` `digest_classify` and `ok` 0

#### Scenario: Storage failure does not fail the turn

- **GIVEN** the database refuses writes
- **WHEN** a chat turn succeeds
- **THEN** the turn returns its answer as usual
- **AND** the log has one Warn line `ai run not stored` and one `ai run` line

#### Scenario: No content is stored

- **WHEN** any AI turn is stored
- **THEN** no column of its row holds the prompt or answer text


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Input tokens exclude the cache

`ai_runs.input_tokens` SHALL hold input tokens that were not read from the cache. When a backend reports input tokens that include the cached ones (Codex), the stored value SHALL be the reported input minus the reported cache-read tokens, and 0 when that is negative; when the backend does not report cache-read tokens the reported input SHALL be stored as is. The `ai run` log line SHALL keep the values as the backend reported them.

#### Scenario: Codex input is normalised

- **WHEN** a Codex turn reports `input_tokens` 50000, `cached_input_tokens` 42000 and `output_tokens` 1200
- **THEN** the stored row has `input_tokens` 8000, `cache_read_tokens` 42000 and `output_tokens` 1200

#### Scenario: ACP input is stored as reported

- **WHEN** an ACP turn reports `inputTokens` 900 and `cachedReadTokens` 30000
- **THEN** the stored row has `input_tokens` 900 and `cache_read_tokens` 30000


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Tool calls are counted per turn

The usage row SHALL count in `tool_calls` the tool-call starts (`EventTool`) the backend emitted during that turn, whether or not the caller asked for events. Tool calls the backend replays while a stored session is resumed SHALL NOT be counted. Counting SHALL NOT change which events reach the caller.

#### Scenario: Tool calls counted without a caller handler

- **GIVEN** an isolated analysis turn opened without an event handler
- **WHEN** the backend starts two tool calls during the turn
- **THEN** the stored row has `tool_calls` 2

#### Scenario: Count restarts each turn

- **GIVEN** a session whose first turn made 4 tool calls
- **WHEN** its second turn makes 1 tool call
- **THEN** the second row has `tool_calls` 1

#### Scenario: Replayed tool calls are not counted

- **GIVEN** resuming a stored session makes the backend replay 5 earlier tool calls
- **WHEN** the first turn after the resume makes 1 tool call
- **THEN** its row has `tool_calls` 1


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Schedule runs record their schedule

A turn run by an agent schedule SHALL store the schedule's id in `schedule_id` and its title at run time in `schedule_title`. Other turns SHALL store NULL in both. Deleting or renaming a schedule SHALL NOT change rows already stored.

#### Scenario: Schedule turn carries its schedule

- **WHEN** agent schedule 12 titled `每日早報` runs
- **THEN** its row has `kind` `schedule`, `schedule_id` 12 and `schedule_title` `每日早報`


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Usage rows are kept for 90 days

The service SHALL delete the `ai_runs` rows whose `ended_at` is more than 90 days before now, one minute after start and every 24 hours after that. Each pass SHALL log the number of rows deleted; a failed pass SHALL log a Warn line and retry at the next pass.

#### Scenario: Old rows are pruned

- **GIVEN** rows ended 91 days ago and 89 days ago
- **WHEN** the prune pass runs
- **THEN** the 91-day-old row is deleted and the 89-day-old row is kept


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Reported and unreported tokens

A usage row SHALL count as reported when `input_tokens` or `output_tokens` is not NULL, and as unreported otherwise. Token sums SHALL include reported rows only, with their NULL token columns counted as 0, and total tokens SHALL be input plus output plus cache read plus cache write. Unreported rows SHALL be counted separately and SHALL NOT be estimated in any way.

#### Scenario: Unreported rows are counted, not estimated

- **GIVEN** 3 reported `claude-code` rows totalling 9000 tokens and 2 `agy` rows without tokens
- **WHEN** usage is summed over those rows
- **THEN** the token total is 9000 and the unreported count is 2


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Usage API

`GET /api/usage` SHALL accept `range` `today`, `7d` or `30d`, treating a missing or unknown value as `7d`, in Taiwan time (UTC+8): `today` from today's 00:00, `7d` from 00:00 six days before today, `30d` from 00:00 twenty-nine days before today. It SHALL return `range`, `since`, `first_recorded_at` (the earliest `ended_at` in the table, null when empty), `totals` (`runs`, `failed`, `tool_calls`, `avg_duration_ms`, `tokens` with `input`, `output`, `cache_read`, `cache_write` and `total`, and `unreported_runs`), `by_source`, `by_backend` and `series`. Each `by_source` and `by_backend` item SHALL carry `runs`, `failed`, `avg_duration_ms`, `tokens_total` and `unreported_runs`, with `tokens_total` null when every row of the item is unreported; `by_source` items SHALL also carry `key`, `kind`, `label` and `tool_calls`, and `by_backend` items `agent` and `model`. `by_source` SHALL group by `kind`, splitting `schedule` by `schedule_id` with key `schedule:<id>` and label `排程 S-<id>（<title>）` using the latest title in the range. Both lists SHALL be ordered by `runs`, most first. `series` SHALL hold one bucket per hour (`HH:00`) for `today`, from `00:00` through the current hour, and one per day (`YYYY-MM-DD`) otherwise, through today, including buckets with no runs, each with `runs`, `tokens_total` and `unreported_runs`. Ranges and buckets SHALL be computed on `ended_at` converted to Taiwan time, not on the stored text. `avg_duration_ms` SHALL average the successful rows only and SHALL be null when the item has no successful row.

#### Scenario: Schedules are split

- **GIVEN** in the last 7 days schedule 12 `每日早報` ran 7 times and schedule 30 `週報` ran once
- **WHEN** `GET /api/usage?range=7d` is read
- **THEN** `by_source` has items with keys `schedule:12` labelled `排程 S-12（每日早報）` with 7 runs and `schedule:30` labelled `排程 S-30（週報）` with 1 run

#### Scenario: Unknown range falls back to 7 days

- **WHEN** `GET /api/usage?range=year` is read
- **THEN** the response has `range` `7d`

#### Scenario: Backend that never reports tokens

- **GIVEN** every `agy` row in the range has no tokens
- **WHEN** `GET /api/usage` is read
- **THEN** the `by_backend` item for `agy` has `tokens_total` null and `unreported_runs` equal to its `runs`

#### Scenario: Today stops at the current hour

- **WHEN** `GET /api/usage?range=today` is read at 17:40
- **THEN** `series` has 18 buckets, `00:00` through `17:00`

#### Scenario: Average duration counts successful runs only

- **GIVEN** in the range one successful turn took 10 seconds and one turn timed out after 300 seconds
- **WHEN** `GET /api/usage` is read
- **THEN** `totals.avg_duration_ms` is 10000

#### Scenario: Empty day is still a bucket

- **GIVEN** no AI turn ran on 2026-12-15
- **WHEN** `GET /api/usage?range=7d` is read on 2026-12-17
- **THEN** `series` has a `2026-12-15` bucket with `runs` 0


<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->

---
### Requirement: Usage tool in the control panel

The Usage tool (`view=usage`) SHALL show the heading `AI 用量` and a range switch `今天`, `近 7 天`, `近 30 天` stored in the `section` query (`today`, `7d`, `30d`, default `7d`). Below it SHALL show four cards: `呼叫次數` with `失敗 <n> 次`, `token` summing reported rows with `其中快取讀取 <n>` (from `tokens.cache_read`, in the same short form as the total) when it is above zero and, on its own line, `另有 <n> 次未回報` when any row is unreported, `工具呼叫`, and `平均耗時` in seconds with one decimal over successful turns, `—` when there is none; then a `依用途` table with columns for the use, runs, failures, tokens, tool calls and average duration; then a `後端與模型` list with one row per agent and model; then a bar chart of runs per bucket of `series`. A token cell SHALL read `未回報` when `tokens_total` is null, the total followed by `（<n> 次未回報）` when it has a value and `unreported_runs` is above zero, and the total alone otherwise. When the range has no runs it SHALL show `這段期間沒有 AI 呼叫`; when the table has no rows at all it SHALL show `升級後開始記錄，之後的 AI 呼叫會顯示在這裡`. A footnote SHALL read `從 <M/D> 開始記錄，保留 90 天；沒回報 token 的後端不估算。` using `first_recorded_at`. The tool SHALL reload its data when it is shown and when the range changes, and SHALL NOT refresh on its own. While another tool is active the Usage tool SHALL take no space on the page. At 390 px wide the name column of the table SHALL stay readable with the table scrolling inside its frame, and the labels under the bars SHALL NOT overlap. When the bars do not fit, the chart SHALL scroll inside its frame and SHALL be shown scrolled to the newest bucket, without scrolling the page. The Mini App SHALL NOT show usage.

#### Scenario: Token card names the cache reads

- **GIVEN** `totals.tokens` has `total` 41800000 and `cache_read` 38000000, and `unreported_runs` is 212
- **WHEN** the Usage tool shows the cards
- **THEN** the `token` card reads `41.8M`, `其中快取讀取 38M` and `另有 212 次未回報`
- **AND** with `cache_read` 0 the card has no `其中快取讀取` line

#### Scenario: Partly unreported source

- **GIVEN** the `chat` item has `tokens_total` 52000 and `unreported_runs` 3
- **WHEN** the Usage tool shows the `依用途` table
- **THEN** the `主對話` row's token cell reads `52K（3 次未回報）`

#### Scenario: Wholly unreported source

- **GIVEN** the `coworker` item has `tokens_total` null
- **WHEN** the Usage tool shows the `依用途` table
- **THEN** the `同事群組` row's token cell reads `未回報`

#### Scenario: Usage takes no space on other tools

- **WHEN** the operator opens the Calendar tool, or any tool other than Usage
- **THEN** the Usage tool is not visible and the height of the page is available to the active tool

#### Scenario: Labels at phone width

- **GIVEN** the range is `近 30 天` at 390 px wide
- **WHEN** the chart is shown
- **THEN** no two visible labels under the bars overlap

#### Scenario: Chart opens at the newest bucket

- **GIVEN** the range is `近 30 天` at 390 px wide
- **WHEN** the chart is shown, or shown again after switching range
- **THEN** the last bar is inside the visible part of the chart and the page is at its top
- **AND** the last bar has a visible label

#### Scenario: Switching range

- **GIVEN** the Usage tool shows `近 7 天`
- **WHEN** the operator selects `今天`
- **THEN** the URL has `section=today`, the data is read with `range=today` and the chart has one bar per hour

<!-- @trace
source: ai-usage-page
updated: 2026-12-21
code:
  - scripts/test-views.cjs
  - services/inbox/telegram.go
  - views/js/usage/usage.js
-->