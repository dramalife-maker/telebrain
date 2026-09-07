## ADDED Requirements

### Requirement: Scheduled digest body runs the full secretary pipeline

When a configured digest clock time is due and a valid user-client session exists, the system SHALL execute the digest body end-to-end for that window: load JSONL activity in `[period_start, period_end]`, resolve missing display names, select unreplied request-like candidates via model judgment, write per-thread period summaries for threads with activity, and deliver a bot-home confirmation list when one or more candidates exist. Completing only a log line or advancing `last_digest_end` without performing those steps SHALL NOT satisfy this requirement. A successful run with zero candidates SHALL still advance the completed-period marker and SHALL NOT send a confirmation list. An `AnalysisFailed` outcome SHALL NOT advance the completed-period marker.

#### Scenario: Due digest with candidates performs analysis summary and confirm

- **WHEN** a digest window is due
- **AND** the window JSONL contains at least one unreplied inbound request that the model classifies as a task
- **THEN** a period summary file is written for that chat and thread
- **THEN** the bot home destination receives a confirmation message whose first line matches the `Inbox 待確認（` prefix form
- **THEN** the completed-period marker advances to that window's `period_end`

#### Scenario: Due digest with no candidates advances without confirm list

- **WHEN** a digest window is due
- **AND** window activity yields zero candidates after filtering and model judgment
- **THEN** the system does not send an inbox confirmation list for that run
- **THEN** the completed-period marker still advances to that window's `period_end`

#### Scenario: Stub-only completion is insufficient

- **WHEN** a digest window is due
- **AND** the process only emits a placeholder log without reading JSONL or writing summaries
- **THEN** that run does not count as a successful digest body under this requirement

##### Example: one DM candidate at 20:00 Taipei

- **GIVEN** scheduler timezone `Asia/Taipei`, window `20260905-1230-2000`, chat `111`, inbound unreplied text classified as a task
- **WHEN** digest runs for that window
- **THEN** summary exists at `<data_dir>/.brain/inbox/summaries/111/_/20260905-1230-2000.md`
- **THEN** bot home receives a message starting with `Inbox 待確認（2026-09-05 1230–2000 Asia/Taipei）`

---

### Requirement: Inbox confirmation callbacks are independent of ask timeouts

Inbox confirmation inline actions SHALL be handled by a dedicated callback path that does not use the timed `ChatAdapter::ask` oneshot map. Choosing add SHALL invoke the local personal-todo write with the multiline `[inbox]` template and mark the triple `captured`. Choosing dismiss SHALL mark `dismissed` without creating a todo. Duplicate callbacks for an already marked triple SHALL be idempotent. These actions SHALL NOT call Notion `create_task`.

#### Scenario: Add callback writes mytodo without ask session

- **WHEN** the operator presses the add action on an inbox confirmation item
- **AND** no `ChatAdapter::ask` pending entry exists for that callback
- **THEN** a local personal todo is created with the `[inbox]` multiline template
- **THEN** the corresponding `(chat_id, thread_id, message_id)` is marked `captured`

#### Scenario: Dismiss callback marks dismissed without todo

- **WHEN** the operator presses the dismiss action on an inbox confirmation item
- **THEN** no new personal todo is created for that message id
- **THEN** that `(chat_id, thread_id, message_id)` is marked `dismissed`

#### Scenario: Ask and inbox callbacks do not cross-consume

- **WHEN** a callback payload is an inbox confirmation action
- **THEN** the handler does not remove or complete an unrelated `ask` pending entry

---

### Requirement: Operators retrieve period summaries through inbox_summary_get

The system SHALL expose an MCP tool named `inbox_summary_get` that accepts a chat id, a thread identity (null or `_` for DM／General), and a `period_id`, and returns the stored UTF-8 Markdown summary text for that path under the inbox summaries root. When no file exists, the tool SHALL return a clear not-found error string. Invoking the tool SHALL NOT append the summary into the live brain session transcript automatically.

#### Scenario: MCP get returns existing summary text

- **WHEN** a summary file exists for chat `111`, thread `_`, period `20260905-1230-2000`
- **AND** a caller invokes `inbox_summary_get` with those identifiers
- **THEN** the tool returns the file's Markdown body

#### Scenario: MCP get reports missing summary

- **WHEN** no summary file exists for the requested chat, thread, and period
- **AND** a caller invokes `inbox_summary_get`
- **THEN** the response clearly indicates not found

#### Scenario: MCP get does not inject into live brain transcript

- **WHEN** `inbox_summary_get` succeeds
- **THEN** the live brain session transcript is not automatically appended with that summary
