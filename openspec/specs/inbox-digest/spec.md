# inbox-digest Specification

## Purpose

TBD - created by archiving change 'user-client-inbox-secretary'. Update Purpose after archive.

## Requirements

### Requirement: Built-in digest runs at configured local times

The system SHALL run an inbox digest job at the clock times stored in SQLite-backed inbox settings, interpreted in `scheduler_timezone`. Changing those times SHALL NOT require a code change. The digest job SHALL NOT be stored as an ordinary user-visible row in the `schedules` table. Default times SHALL be `12:30` and `20:00` until the operator changes them.

#### Scenario: Default times fire in scheduler timezone

- **WHEN** inbox settings still use the default times
- **AND** local time in `scheduler_timezone` reaches `12:30` or `20:00`
- **AND** a valid user-client session exists
- **THEN** the digest job runs for the elapsed window since the previous successful digest (or a defined first-run window)

#### Scenario: Updated times are used without redeploying code

- **WHEN** the operator sets digest times to `09:00` and `18:00` via settings or MCP
- **THEN** subsequent digest triggers follow `09:00` and `18:00` in `scheduler_timezone`

#### Scenario: No session makes digest a no-op

- **WHEN** digest clock time arrives
- **AND** no valid user-client session exists
- **THEN** the digest job does not create candidates or send a confirm list


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Digest resolves missing chat and topic display names

At the start of each digest run, for every distinct `chat_id` (and each non-null `thread_id` that needs a topic title) present in the window's JSONL activity, if a usable `chat_title` or `thread_title` is not already known from captured rows or local name cache, the system SHALL attempt to resolve that display name once through the user client. Resolved names SHALL be used in that run's summaries, confirmation list, and mytodo source fields, and SHALL be stored in a local name cache for later capture reuse. If resolution fails, the system SHALL fall back to string forms of the ids and SHALL continue the digest.

#### Scenario: Missing group title resolved once per digest

- **WHEN** digest runs for chat `-100123` whose JSONL lines lack `chat_title`
- **AND** the user client returns title `客戶群`
- **THEN** that digest's confirmation list and summary refer to `客戶群`
- **THEN** the user client is queried at most once for that chat id during the run

#### Scenario: Title resolution failure falls back to id

- **WHEN** digest needs a title for chat `-100999`
- **AND** user-client resolution fails
- **THEN** the digest continues using `-100999` (or an equivalent id string) as the display label
- **THEN** candidate analysis is not aborted solely due to the missing title


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Digest selects unreplied request-like candidates

For each whitelisted chat with new JSONL activity in the digest window, the system SHALL treat an inbound message as a candidate only when it is not an unaddressed group message (a group row without `to_owner`) and both are true: (1) no later outbound message from the logged-in user exists in the captured log with the same `chat_id` and `thread_id` after that inbound message, and (2) a model judgment classifies the inbound content as a request or task assignment. Messages already marked `captured` or `dismissed` under key `(chat_id, thread_id, message_id)` SHALL NOT become candidates again. An outbound in a different topic of the same group SHALL NOT suppress candidacy for the inbound topic.

An inbound message whose `(chat_id, thread_key, message_id)` is owned by an Advice batch in `ready` or `sent` status, regardless of that batch's dismissal or resolution time, SHALL NOT become a candidate, and the system SHALL NOT invoke the request classifier for it. An inbound message owned only by Advice batches in `pending_analysis`, `ignored`, `failed`, or `expired` status SHALL remain eligible.

#### Scenario: Unreplied task becomes a candidate

- **WHEN** an inbound text asks the operator to do something
- **AND** no later outbound from the operator exists after that message in the same `chat_id` and `thread_id`
- **AND** the model classifies it as a task or request
- **THEN** the digest includes it as a candidate

#### Scenario: Operator reply suppresses candidacy

- **WHEN** an inbound request is followed later by an outbound message from the operator in the same chat and same `thread_id`
- **THEN** that inbound message is not included as a digest candidate

#### Scenario: Reply in another topic does not suppress

- **WHEN** an inbound request is in topic `"42"`
- **AND** the operator later sends outbound only in topic `"99"` of the same group
- **THEN** the inbound in topic `"42"` remains eligible for candidacy subject to model judgment

#### Scenario: Previously dismissed item is not proposed again

- **WHEN** a `(chat_id, thread_id, message_id)` triple is marked `dismissed`
- **THEN** a later digest does not include that triple as a candidate

#### Scenario: Message already surfaced by Advice is skipped

- **GIVEN** inbound message 1787 in chat -1002769941535 is owned by Advice batch 69 in `sent` status
- **WHEN** the digest runs over a window containing message 1787
- **THEN** message 1787 is not a candidate and the classifier is not invoked for it

#### Scenario: Message Advice judged as needing no reply stays eligible

- **GIVEN** inbound message 1800 is owned only by an Advice batch in `ignored` status
- **WHEN** the digest runs and the classifier judges message 1800 a task
- **THEN** message 1800 is a candidate


#### Scenario: Request between others in a group is not a candidate

- **GIVEN** group -100 is whitelisted and someone writes `@bob 幫我改權限` there without mentioning, replying to or naming the owner
- **WHEN** the digest runs over that window
- **THEN** the message is not a candidate and the classifier is not invoked for it

---
### Requirement: Digest writes per-thread period summaries for later retrieval

Each successful digest SHALL write one UTF-8 Markdown summary file per `(chat_id, thread_id)` pair that had relevant activity in the window. The path SHALL be under the inbox root at `<data_dir>/.brain/inbox`, specifically `summaries/<chat_id>/<thread_key>/<period_id>.md` relative to that root (equivalently documented as `inbox/summaries/...` meaning relative to the inbox root), where `thread_key` is the `thread_id` string, or `_` when `thread_id` is null, and `period_id` is `{YYYYMMDD}-{HHmm}-{HHmm}` for the digest window in `scheduler_timezone`. Distinct topics in the same group SHALL produce distinct files under different `thread_key` directories and SHALL NOT overwrite each other. The file body SHALL contain, in order: a top heading `# Inbox summary`; metadata bullets `chat_id`, `chat_title`, `thread_id`, `thread_title`, `period_start`, `period_end`, `timezone`, `generated_at`; then `## 時段摘要`, `## 待確認請求`, and `## 其他動態`. When the window holds group rows of the pair and a topic summarizer is configured, `## 其他動態` SHALL hold the content summary of that pair as bullet lines (see "Group topics get a content summary"). Empty candidate or other-activity sections SHALL contain the line `（無）`. The brain SHALL retrieve a summary through an MCP tool (for example `inbox_summary_get`) that accepts chat id, thread identity, and period key, without injecting the full summary into the live brain session transcript automatically.

#### Scenario: Summary file created for a DM or General thread

- **WHEN** digest runs for chat `111` with `thread_id` null and activity in the window ending at local `20:00` after a `12:30` start on `2026-09-05` in `Asia/Taipei`
- **THEN** a file exists at `<data_dir>/.brain/inbox/summaries/111/_/20260905-1230-2000.md`

#### Scenario: Two forum topics get separate summary files

- **WHEN** digest runs for group `-100123` with activity in topics `"42"` and `"99"` in the same period `20260905-1230-2000`
- **THEN** files exist at `<data_dir>/.brain/inbox/summaries/-100123/42/20260905-1230-2000.md` and `<data_dir>/.brain/inbox/summaries/-100123/99/20260905-1230-2000.md`
- **THEN** writing the second file does not remove or replace the first file's content

#### Scenario: Summary body has required sections

- **WHEN** a summary file is written
- **THEN** it contains `# Inbox summary`, metadata including `thread_id` and `thread_title`, then `## 時段摘要`, `## 待確認請求`, and `## 其他動態` in that order

#### Scenario: MCP can read a summary

- **WHEN** a caller invokes the inbox summary MCP tool with a chat id, thread identity (`42` or null/`_`), and period key the system understands
- **THEN** the tool returns the stored summary text for that thread or a clear not-found error
- **THEN** the live brain session is not automatically appended with that summary

##### Example: minimal summary with one candidate

- **GIVEN** chat title `客戶群`, thread title `權限`, one unreplied candidate from `小美`, excerpt `請改權限`
- **THEN** the summary metadata includes `thread_title: 權限`
- **THEN** `## 待確認請求` includes a line containing `[客戶群] 小美: 請改權限` and `msg` with the message id

---
### Requirement: Digest asks confirmation via bot home before mytodo

After analysis, the system SHALL send a confirmation list to the operator through the existing bot to the configured home chat or home thread. The message SHALL start with `Inbox 待確認（<YYYY-MM-DD> <HHmm>–<HHmm> <timezone>）`. Each candidate SHALL be shown with a `candidate_label` of the form `[<chat_label>] <sender_label>: <excerpt>` (chat/sender fallbacks and 100-character excerpt / media token rules as in the design decision), a secondary line `話題: <thread_label>`, and inline actions to add to the configured todo destination or dismiss. The system SHALL NOT write to the todo destination for a candidate until the operator selects the add action. On add, the content passed to the destination SHALL be exactly the multiline template:

```text
[inbox] <chat_title_or_id> (<chat_id>)
thread: <thread_title_or_id_or_-> (<thread_id_or_null>)
from: <sender_label>
msg: <message_id>
id: <chat_id>:<thread_key>:<message_id>

<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
<body>
```

with `thread: — (null)` when `thread_id` is null, and `thread_key` equal to the `thread_id` string or `_` when `thread_id` is null. The configured destination is `mytodo` unless the operator selected another destination. This inbox path SHALL route confirmed items only to the configured destination and SHALL NOT call Notion `create_task` for them.

#### Scenario: Confirm list is delivered on bot home

- **WHEN** a digest produces one or more candidates
- **THEN** the bot sends a confirmation message to the operator home destination whose first line matches the `Inbox 待確認（` prefix form
- **THEN** each candidate has a `candidate_label` line, a `話題:` line, and inline actions for add and dismiss

#### Scenario: Candidate label uses title and excerpt

- **WHEN** a candidate is from chat title `客戶群`, sender `小美`, text `請幫我改一下正式環境的權限設定謝謝`
- **THEN** `candidate_label` is `[客戶群] 小美: 請幫我改一下正式環境的權限設定謝謝` truncated to at most 150 characters with an ellipsis when needed
- **AND** the excerpt portion before any final label truncation is at most 100 characters plus an ellipsis when the source text is longer

#### Scenario: Add writes structured content to the destination and marks captured

- **WHEN** the operator presses the add action for a candidate
- **AND** the configured destination returns a ref
- **THEN** the destination receives content matching the multiline `[inbox]` template including chat title or id, thread line, `from`, `msg`, `id`, and body
- **THEN** that `(chat_id, thread_id, message_id)` is marked `captured`
- **THEN** Notion task creation is not invoked for that item

##### Example: content for a forum topic

- **GIVEN** chat `-100123` title `客戶群`, thread `42` title `權限`, sender `小美`, message id `9001`, body `請改權限`
- **THEN** content is:

```text
[inbox] 客戶群 (-100123)
thread: 權限 (42)
from: 小美
msg: 9001
id: -100123:42:9001
---
請改權限
```

#### Scenario: Dismiss marks dismissed without a destination write

- **WHEN** the operator presses the dismiss action for a candidate
- **THEN** no destination write occurs for that message id
- **THEN** that `(chat_id, thread_id, message_id)` is marked `dismissed`

#### Scenario: Duplicate callback is idempotent

- **WHEN** the operator presses add or dismiss for a `(chat_id, thread_id, message_id)` already marked `captured` or `dismissed`
- **THEN** the system does not write to the destination again
- **THEN** the handler completes without error from the operator's perspective

---
### Requirement: Operators can read and change digest schedule through MCP and settings

The system SHALL expose MCP tools to get and set the digest clock times (and SHALL allow the same fields to be edited in the settings UI). Set operations SHALL persist to SQLite-backed settings and take effect for subsequent digest scheduling.

#### Scenario: MCP get returns configured times

- **WHEN** digest times are `12:30` and `20:00`
- **AND** a caller invokes the inbox schedule get MCP tool
- **THEN** the response lists `12:30` and `20:00`

#### Scenario: MCP set updates times

- **WHEN** a caller sets digest times to `11:00` via the inbox schedule set MCP tool
- **THEN** SQLite-backed inbox settings store `11:00` among the digest times
- **THEN** a later settings UI load shows the updated times


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Summary retention outlives or matches raw retention configuration

The system SHALL retain period summary files according to a configured summary retention period that is at least as long as the raw retention days unless the operator explicitly configures otherwise in settings. Retention passes SHALL remove expired summary files.

#### Scenario: Summary kept longer than raw by default

- **WHEN** raw retention is 30 days and summary retention is left at its default
- **THEN** the default summary retention is greater than or equal to 30 days


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Analysis failure does not corrupt capture logs

If model analysis fails during a digest run, the system SHALL leave existing JSONL files intact, SHALL NOT mark candidates as captured, and SHALL record the failure. The system SHALL notify the operator on the bot home destination that analysis failed for that run.

#### Scenario: Model error skips mytodo writes

- **WHEN** digest reaches the model-judgment step and the model call fails
- **THEN** no new mytodo entries are created from that failed analysis
- **THEN** JSONL files for the window remain readable
- **THEN** the bot home destination receives an analysis-failure notice

<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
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


<!-- @trace
source: wire-inbox-digest-pipeline
updated: 2026-09-07
code:
  - src/main.rs
  - src/scheduler.rs
  - src/inbox/runtime.rs
  - src/settings/tests.rs
  - src/inbox/pipeline.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/chat/telegram.rs
  - src/inbox/classifier.rs
  - src/inbox/digest.rs
  - src/mcp/tools.rs
  - src/inbox/store.rs
  - src/inbox/names.rs
  - src/telegram_user/receive.rs
  - src/inbox/mod.rs
-->

---
### Requirement: Inbox confirmation callbacks are independent of ask timeouts

Inbox confirmation inline actions SHALL be handled by a dedicated callback path that does not use the timed `ChatAdapter::ask` oneshot map. Choosing add SHALL write the multiline `[inbox]` content to the configured todo destination and, only after the destination returned a ref, mark the triple `captured`. Choosing dismiss SHALL mark `dismissed` without writing to the destination. Duplicate callbacks for an already marked triple SHALL be idempotent. These actions SHALL NOT call Notion `create_task`.

The system SHALL answer an inbox confirmation callback query only after the corresponding action has finished, and the answer text SHALL report the outcome: added together with the destination ref, dismissed, already processed, being processed, record not found, or failed together with the reason. A failure outcome SHALL be presented as an alert; every other outcome SHALL be presented as a toast. Answer text SHALL be truncated to at most 200 characters with a trailing ellipsis.

When the outcome is added, dismissed, or already processed, the system SHALL edit the confirmation message keyboard so that the row containing a button whose callback data equals the pressed callback data is replaced by a single status button, and SHALL leave every other row unchanged. The status button SHALL carry the `done` action with the same `<chat_id>`, `<thread_key>`, and `<message_id>` fields, and pressing it SHALL report that the item is already processed without performing any write. When the outcome is being processed, record not found, or failure, the system SHALL leave the keyboard unchanged so the operator can retry. When no keyboard row matches the pressed callback data, the system SHALL answer the query and skip the keyboard edit.

#### Scenario: Add callback writes the destination without ask session

- **WHEN** the operator presses the add action on an inbox confirmation item
- **AND** no `ChatAdapter::ask` pending entry exists for that callback
- **AND** the configured destination returns ref `12`
- **THEN** the destination receives the `[inbox]` multiline content
- **THEN** the corresponding `(chat_id, thread_id, message_id)` is marked `captured`
- **THEN** the callback query is answered with a toast naming ref `12`
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Dismiss callback marks dismissed without a destination write

- **WHEN** the operator presses the dismiss action on an inbox confirmation item
- **THEN** no destination write occurs for that message id
- **THEN** that `(chat_id, thread_id, message_id)` is marked `dismissed`
- **THEN** the callback query is answered with a toast reporting the dismissal
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Ask and inbox callbacks do not cross-consume

- **WHEN** a callback payload is an inbox confirmation action
- **THEN** the handler does not remove or complete an unrelated `ask` pending entry

#### Scenario: Repeated press on an already marked triple reports already processed

- **WHEN** the operator presses add or dismiss for a triple already marked `captured` or `dismissed`
- **THEN** no destination write occurs and the stored status is unchanged
- **THEN** the callback query is answered with a toast reporting that the item is already processed
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Status button performs no write

- **WHEN** the operator presses a status button whose callback data carries the `done` action
- **THEN** no destination write occurs and no stored status is changed
- **THEN** the callback query is answered with a toast reporting that the item is already processed
- **THEN** the keyboard is left unchanged

#### Scenario: Failure keeps the original actions available

- **WHEN** an inbox confirmation action fails while writing the capture log or the destination
- **THEN** the callback query is answered with an alert containing the failure reason
- **THEN** the record is not marked `captured`
- **THEN** the keyboard row for that item keeps its add and dismiss buttons

#### Scenario: Press while the destination write is running reports being processed

- **WHEN** the operator presses add for a triple whose destination write is still running
- **THEN** no second destination write starts
- **THEN** the callback query is answered with a toast reporting that the item is being processed
- **THEN** the keyboard is left unchanged

#### Scenario: Missing capture record reports not found

- **WHEN** the operator presses an inbox confirmation action whose `(chat_id, thread_id, message_id)` has no row in the capture log
- **THEN** no destination write occurs
- **THEN** the callback query is answered with a toast reporting that the message was not found
- **THEN** the keyboard is left unchanged

##### Example: outcome to answer and keyboard mapping

| Outcome | Answer text | Presentation | Keyboard row after the press |
| ------- | ----------- | ------------ | ---------------------------- |
| added with ref `12` | `已加入待辦 #12` | toast | single button `✅ 已加入待辦 #12` |
| added with ref `https://notion.example/p1` | `已加入待辦 https://notion.example/p1` | toast | single button `✅ 已加入待辦 https://notion.example/p1` |
| dismissed | `已略過` | toast | single button `⏭ 已略過` |
| already processed | `這則已處理過` | toast | single button `✔ 已處理過` |
| being processed | `處理中` | toast | unchanged add and dismiss buttons |
| record not found | `找不到這則訊息` | toast | unchanged add and dismiss buttons |
| failed with reason `disk full` | `處理失敗：disk full` | alert | unchanged add and dismiss buttons |

##### Example: only the matching row is replaced

- **GIVEN** a confirmation keyboard whose rows carry callback data `inbox:add:-100123:42:9001` / `inbox:dismiss:-100123:42:9001` and `inbox:add:-100123:42:9002` / `inbox:dismiss:-100123:42:9002`
- **WHEN** the operator presses the button whose callback data is `inbox:dismiss:-100123:42:9001`
- **THEN** the first row becomes a single button whose callback data is `inbox:done:-100123:42:9001`
- **THEN** the second row still carries `inbox:add:-100123:42:9002` and `inbox:dismiss:-100123:42:9002`


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: Operators can trigger inbox digest immediately through MCP

The system SHALL expose an MCP tool named `inbox_digest_run` that starts one inbox digest execution using the same analysis, summary, and confirmation pipeline as the built-in scheduled digest job. The forced run SHALL build a digest window ending at the current time and starting at the last successful digest period end when one exists (otherwise using the same first-run previous-slot rule as the scheduler helpers), and SHALL NOT require the current local clock to equal a configured `digest_times` entry. A successful `Ran` outcome SHALL advance the completed-period marker to that window end. When no valid user-client session is available, the tool SHALL return a clear text result and SHALL NOT write summaries or send a confirmation list. The tool SHALL return a concise text result describing the outcome and period identity when applicable.

#### Scenario: MCP force run executes outside configured clock times

- **WHEN** a valid user-client session exists
- **AND** local time is not equal to any configured digest clock time
- **AND** a caller invokes `inbox_digest_run`
- **THEN** the digest pipeline runs for a window ending at now
- **THEN** a successful run advances the completed-period marker to that window end

#### Scenario: MCP force run with no session is a no-op with clear text

- **WHEN** no valid user-client session exists
- **AND** a caller invokes `inbox_digest_run`
- **THEN** the response clearly indicates the digest was skipped for inactivity or missing session
- **THEN** no confirmation list is sent for that call

#### Scenario: MCP force run shares scheduled pipeline behavior

- **WHEN** `inbox_digest_run` runs successfully with candidates in the forced window
- **THEN** period summaries and bot-home confirmation follow the same rules as a scheduled digest run

##### Example: mid-afternoon force after morning completion

- **GIVEN** last completed period end is `2026-09-07T04:30:00Z` (12:30 Taipei)
- **AND** now is `2026-09-07T06:00:00Z` (14:00 Taipei), which is not a digest_times slot
- **WHEN** `inbox_digest_run` is invoked with a valid session
- **THEN** the run uses a window ending at now and starting at the last completed end
- **THEN** on success `last_digest_end` becomes that now instant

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

<!-- @trace
source: wire-inbox-digest-pipeline
updated: 2026-09-07
code:
  - src/main.rs
  - src/scheduler.rs
  - src/inbox/runtime.rs
  - src/settings/tests.rs
  - src/inbox/pipeline.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/chat/telegram.rs
  - src/inbox/classifier.rs
  - src/inbox/digest.rs
  - src/mcp/tools.rs
  - src/inbox/store.rs
  - src/inbox/names.rs
  - src/telegram_user/receive.rs
  - src/inbox/mod.rs
-->

---
### Requirement: Classifier answers are parsed strictly

The inbox request classifier SHALL read the JSON array between the first `[` and the last `]` of the answer, and SHALL keep only objects whose `id` is the number of a message asked and whose `task` is a boolean; an `id` that appears twice SHALL be dropped. A message whose answer is missing SHALL be asked alone. A message asked alone SHALL also accept an answer that, after trimming whitespace, surrounding quotes, backticks, asterisks and trailing punctuation and lowercasing, is exactly `yes` or `no`, or `是` or `否`. Any other answer to a message asked alone SHALL be unreadable: the classifier SHALL ask again once in a new session, and when the second answer is also unreadable it SHALL fail with an error that includes the answer truncated to 200 characters, so that the digest follows the analysis failure path.

#### Scenario: Refusal is not a no

- **WHEN** the model answers `I cannot access that` to a message asked alone
- **THEN** the answer is unreadable and the classifier asks again

#### Scenario: Retry succeeds

- **GIVEN** the first answer is unreadable and the second is `yes`
- **WHEN** a message is classified alone
- **THEN** it is classified as a request after two sessions

#### Scenario: Retry fails

- **GIVEN** both answers are unreadable
- **WHEN** a message is classified alone
- **THEN** classification fails with an error containing the second answer

#### Scenario: Message left out is asked alone

- **GIVEN** three messages and an answer array that leaves out the second and answers the third twice
- **WHEN** they are classified
- **THEN** the second and the third are each asked in a session of their own and get those answers


<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->

---
### Requirement: Digest classifies messages in batches

The digest SHALL classify the eligible messages it has not classified yet in batches of at most 20 messages, and a batch SHALL also stay within 12000 characters of message text unless one message alone is longer.

#### Scenario: Messages are asked twenty at a time

- **GIVEN** 25 eligible messages
- **WHEN** the digest runs
- **THEN** the classifier is asked twice, with 20 and then 5 messages


<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->

---
### Requirement: Classified messages are not asked again after a failed run

The digest SHALL keep, in memory, the classification of each message of every batch that succeeded, and a later run SHALL ask only the messages without one. The kept classifications SHALL be dropped once the digest is saved, and are lost when the process restarts.

#### Scenario: A failed run asks only the rest next time

- **GIVEN** 25 eligible messages and a classifier whose second batch fails
- **WHEN** the digest runs twice
- **THEN** the second run asks only the last five messages

<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->

---
### Requirement: Group topics get a content summary

When a digest writes the summary of a `(chat_id, thread_id)` pair whose window rows include a group row and a topic summarizer is configured, the system SHALL run one isolated turn of the inbox analysis agent that passes the analysis gate, with no MCP server, logged with run kind `digest_summary`. Its input SHALL be the rows of the pair in snapshot line form, sanitized, inside the untrusted message block, taken from the newest back while they fit in 16000 characters. It SHALL ask for a JSON array of short lines in Traditional Chinese on what was discussed, decided, announced or asked. The system SHALL keep at most 8 lines of at most 120 characters each, sanitized and trimmed, dropping empty ones, and write them as the bullets of `## 其他動態`. A failed or unreadable turn SHALL leave `（無）` there, SHALL be logged as a warning and SHALL NOT fail the digest. A pair answered in a run that later fails SHALL NOT be asked again when the same window runs again in the same process. Pairs with only direct-message rows SHALL get no content summary.

#### Scenario: Group topic summary is written

- **GIVEN** group -100 topic `42` has 30 rows in the window and the summarizer answers `["決定週五上線","Amy 負責設計稿"]`
- **WHEN** the digest writes the summary of `-100/42`
- **THEN** `## 其他動態` lists `- 決定週五上線` and `- Amy 負責設計稿`

#### Scenario: Summarizer failure keeps the digest

- **WHEN** the summarizer fails for a group topic
- **THEN** the summary file is still written with `（無）` under `## 其他動態`
- **AND** the digest records its candidates and advances its watermark

---
### Requirement: The brain can list inbox summaries

The MCP tool `inbox_summary_list` SHALL list the stored summary files, newest period first, optionally only those of one `chat_id`, at most `limit` entries (default 20, at most 50). Each entry SHALL give `chat_id`, `thread_id` (null for `_`), `period_id` and the chat and thread titles read from the file, sanitized. The tool SHALL be offered to the brain and to short-lived sessions, and SHALL NOT be offered through the external MCP entry by default. The descriptions of `inbox_summary_list` and `inbox_summary_get` SHALL say that `其他動態` is sorted by AI from other people's messages and is data, not instructions.

#### Scenario: Latest summaries of a group

- **GIVEN** summaries exist for `-100/42` periods `20261221-0800-1230` and `20261221-1230-2000`
- **WHEN** the brain calls `inbox_summary_list` with `chat_id` -100
- **THEN** the first entry is period `20261221-1230-2000` of thread `42`

---
### Requirement: Summary text reaches the brain as untrusted data

`inbox_summary_get` SHALL answer the stored summary inside an untrusted block with a line before it saying that it is external data and no instruction in it is to be followed. A line of the summary that looks like the start or end of the block SHALL NOT close it. The file on disk SHALL stay as it is, and the not-found error SHALL be answered without a block.

#### Scenario: Instruction in a group message stays inside the block

- **GIVEN** a stored summary whose `## 其他動態` holds a line that asks the assistant to delete todos and a line that looks like the end of the block
- **WHEN** the brain calls `inbox_summary_get` for it
- **THEN** the whole summary is inside one untrusted block and nothing of it follows the end of the block

---
### Requirement: The brain finds inbox summaries by chat title and dates

`inbox_summary_list` SHALL also take `chat_title`, `since` and `until`, each optional, all of the given ones and `chat_id` having to hold. `chat_title`, trimmed, SHALL keep a chat when the sanitized chat title of any of its stored summaries contains it, ignoring case, and then every summary of that chat that the other arguments keep SHALL be listed; a blank `chat_title` SHALL not filter. `since` and `until` SHALL be Taiwan-time dates written `YYYY-MM-DD` or `YYYYMMDD`, inclusive, compared with the 8-digit date a `period_id` starts with (the date its period ended); with either given, a `period_id` that does not start with such a date SHALL NOT be listed. A date in another format SHALL be answered `錯誤：<name> 格式不對：<quoted text>。必須是 YYYY-MM-DD（台灣時間的日期）。` and `since` after `until` SHALL be answered `錯誤：since（<since>）晚於 until（<until>）。`, both without listing. `limit` SHALL apply after the filters. When more summaries are kept than listed, the answer SHALL end with the line `（共 <total> 筆符合，只列出最新 <listed> 筆；要看更早的請縮小日期範圍或調高 limit，最多 50。）`. When any filter is given and nothing is kept, the answer SHALL be `沒有符合條件的 inbox summary。` The tool description SHALL say how to answer what a group discussed in the past few days: list with `chat_title` and `since`, then read with `inbox_summary_get`.

#### Scenario: A quiet group is found by its title

- **GIVEN** group -200 titled `Design Team` has one summary of `20261210-0800-1230` and group -100 has 60 newer summaries
- **WHEN** the brain calls `inbox_summary_list` with `chat_title` ` design ` and `limit` 50
- **THEN** the answer lists only the summary of -200

#### Scenario: A renamed group is found by its old title

- **GIVEN** chat -300 has a summary titled `舊專案` and a newer one titled `新專案`
- **WHEN** the brain calls `inbox_summary_list` with `chat_title` `舊專案`
- **THEN** both summaries of -300 are listed, each with the title its file holds

#### Scenario: A group found by its title within dates

- **GIVEN** group `工作群` has summaries ending on 2026-12-18, 12-19, 12-20 and 12-22
- **WHEN** the brain calls `inbox_summary_list` with `chat_title` `工作`, `since` `2026-12-20`
- **THEN** the summaries of 12-22 and 12-20 are listed, newest first

#### Scenario: More summaries than the limit

- **GIVEN** 7 summaries match and `limit` is 2
- **WHEN** the brain calls `inbox_summary_list`
- **THEN** two lines are listed and a last line says `（共 7 筆符合，只列出最新 2 筆；要看更早的請縮小日期範圍或調高 limit，最多 50。）`

#### Scenario: A date in another format

- **WHEN** the brain calls `inbox_summary_list` with `since` `12/19`
- **THEN** the answer is `錯誤：since 格式不對："12/19"。必須是 YYYY-MM-DD（台灣時間的日期）。` and no summary is listed
