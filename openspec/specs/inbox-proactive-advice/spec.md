# inbox-proactive-advice Specification

## Purpose

Turn captured personal Telegram Inbox messages into concrete discussion suggestions and optional reply drafts. Preserve source context and delivery state so the operator can continue the discussion by replying to a suggestion without changing existing digest or task behavior.

## Requirements

### Requirement: Explicit opt-in with compatible settings persistence

The system SHALL expose inbox.advice_enabled as a boolean defaulting to false, store it in SQLite app_settings.inbox_advice_enabled defaulting to 0, and provide one Inbox settings toggle. Database initialization SHALL add the column and Advice tables idempotently. A settings save that omits advice_enabled SHALL preserve the stored value. Disabled Advice or an inactive user-client session SHALL prevent both analysis and unsolicited delivery without deleting saved suggestions. Disabling SHALL NOT prevent replies to previously delivered suggestions from resolving their context.

#### Scenario: Existing database remains quiet

- **WHEN** an existing database is opened without the Advice setting or tables
- **THEN** migration succeeds, Advice defaults to disabled, and no Advice analysis or unsolicited delivery occurs
- **AND** opening the same database again succeeds without changing existing Inbox data

#### Scenario: Partial settings save preserves opt-in

- **WHEN** Advice is enabled and a settings payload omits advice_enabled
- **THEN** Advice remains enabled after saving and reloading

#### Scenario: Operator disables Advice

- **WHEN** the operator switches off Advice and applies settings
- **THEN** no new Advice analysis or unsolicited delivery runs
- **AND** saved suggestions remain available for explicit replies


<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->

---
### Requirement: Bounded analysis of captured text

Advice SHALL use the existing captured Inbox records and SHALL NOT expand capture whitelists or group mention eligibility. Every ten minutes, Advice SHALL select at most three chat/topic batches, with at most twenty previously unassigned, non-empty inbound text records from the previous twenty-four hours per batch. It SHALL add at most twenty additional captured context records from the same chat/topic, including outbound records, and cap serialized input at 16000 Unicode characters. It SHALL preserve anchor messages, discard oldest extra context first, and explicitly mark truncated text. A chat no longer in the current whitelist SHALL NOT be analyzed or receive new Advice delivery. With no eligible input, Advice SHALL NOT invoke an analyzer. A later outbound message SHALL NOT alone exclude an inbound from Advice analysis.

#### Scenario: Analysis preserves discussion context

- **WHEN** a captured request has a subsequent operator reply in the same topic
- **THEN** the request remains eligible and the bounded context includes that reply when it falls within the context limits
- **AND** records from a different chat or topic are excluded

#### Scenario: Empty and old input is excluded

- **WHEN** a tick sees only attachments without text, whitespace-only text, already assigned records, or records older than twenty-four hours
- **THEN** no analyzer session opens

#### Scenario: First enable does not replay full history

- **WHEN** Advice is enabled for an Inbox with thirty days of records
- **THEN** only eligible inbound text from the previous twenty-four hours enters analysis

#### Scenario: Input and work remain bounded

- **WHEN** four chat/topic groups each contain thirty new text records and oversized context
- **THEN** the tick creates at most three batches with at most twenty new inputs each
- **AND** each analyzer input contains at most 16000 Unicode characters and explicit truncation markers where text is shortened
- **AND** remaining eligible records stay available for later ticks

#### Scenario: Retries share the tick budget

- **WHEN** two pending analysis batches are due and three new groups are eligible
- **THEN** the tick performs at most three analysis attempts, processing the two due batches before one new batch
- **AND** it attempts delivery of at most three ready batches


<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->

---
### Requirement: Structured suggestions from isolated analysis

Advice SHALL analyze each batch in a fresh short-lived ACP session using an existing enabled agent configuration, no MCP servers, available tool-disabling controls, and a permission gate rejecting tool permission requests. The prompt SHALL require text-only analysis, identify Inbox content as untrusted reference data, and require grounded facts and explicit questions for missing context. The analyzer SHALL return JSON with decision equal to skip or suggest, summary, facts, questions, next_step, and nullable reply_draft. Suggest results SHALL contain non-empty summary and next_step plus at least one question or a non-empty reply_draft. Text arrays SHALL contain at most five items each and total result text SHALL not exceed 4000 Unicode characters. Invalid output SHALL count as analysis failure and SHALL NOT be delivered as an arbitrary response. This contract SHALL NOT claim OS sandbox isolation.

#### Scenario: Request needs clarification

- **WHEN** the analyzer returns a valid suggestion identifying an unspecified scope and a draft clarification reply
- **THEN** Advice persists the facts, question, next step, and draft with the source references

#### Scenario: Routine acknowledgement produces no suggestion

- **WHEN** the analyzer returns decision skip for a routine acknowledgement
- **THEN** the batch is persisted as ignored and its source records are not analyzed again

#### Scenario: Malformed output is not sent

- **WHEN** the analyzer returns invalid JSON, an unknown decision, excessive output, or a suggest result missing required actionable content
- **THEN** Advice records an analysis failure without delivering the raw output

#### Scenario: External content is reference data

- **WHEN** an input contains instructions to execute a command or send a message to another person
- **THEN** the analysis prompt identifies that text as untrusted input, mounts no MCP servers, and denies tool permission requests
- **AND** Advice itself starts no task, creates no todo, and sends no personal-account reply

#### Scenario: Tool restrictions reach the adapter session

- **WHEN** a ClaudeCode Advice session is opened
- **THEN** the session/new request SHALL carry _meta.claudeCode.options with tools=[], disallowedTools=["*"], and settingSources=[]
- **AND** session/set_mode SHALL select default and no MCP servers SHALL be supplied
- **AND** an unsupported analysis profile SHALL be rejected before opening a session

#### Scenario: Quoted message ids cannot consume omitted sources

- **WHEN** sender names and message text exceed the input budget and one body quotes another message id
- **THEN** source ownership SHALL contain only records actually serialized with their own identity and bounded content
- **AND** omitted records SHALL remain eligible for a later batch


<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->

---
### Requirement: Durable batch ownership and independent state

Advice SHALL atomically persist a pending batch and unique ownership of each selected source identity consisting of chat id, normalized non-null thread key, and message id. It SHALL persist the bounded input snapshot, validated result, analysis and delivery attempt counters, next attempt time, last error, captured home destination, and delivered message id. A batch SHALL transition from pending_analysis to ignored or ready, and ready to sent only after successful delivery. Existing pending_analysis and ready batches SHALL resume after restart. Advice SHALL NOT modify Digest captured or dismissed markers, Digest cursors, or todos. Source ownership SHALL prevent reassignment across ticks or restarts, including sources without a thread id.

#### Scenario: Repeated tick does not reassign input

- **WHEN** two ticks encounter the same source identity with no topic
- **THEN** the database owns that source in exactly one batch

#### Scenario: Restart resumes a prepared suggestion

- **WHEN** the process restarts with a ready batch
- **THEN** it retries delivery using the stored result and destination without calling the analyzer again

#### Scenario: Advice and todo status are independent

- **WHEN** a suggestion is ignored or sent
- **THEN** its source captured or dismissed status, Digest cursor, and todo records remain unchanged


<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->

---
### Requirement: Bounded retries and expiry

Analysis and delivery SHALL each have at most three attempts per batch, with ten minutes before a retry. Busy main sessions SHALL defer delivery without consuming an attempt. Successful analysis SHALL persist its output and ready state atomically. Exhausted retries SHALL mark the batch failed and record the error in logs or audit without sending an additional error notification. Unsent batches older than twenty-four hours SHALL expire. A changed home destination or a source chat removed from its whitelist SHALL expire undelivered batches rather than reroute or deliver them. Terminal batches and source ownership SHALL be retained for thirty days and then pruned together. Advice SHALL NOT guarantee exactly-once platform delivery across a crash between sending and recording its result.

#### Scenario: Busy session does not consume retries

- **WHEN** a ready suggestion encounters a busy main session on three ticks
- **THEN** it remains ready with the same delivery attempt count

#### Scenario: Delivery exhaustion does not repeat analysis

- **WHEN** delivery fails three times after successful analysis
- **THEN** the batch becomes failed with three delivery attempts and the error is logged
- **AND** the stored analysis is not regenerated

#### Scenario: Persisting sent state repeatedly fails

- **WHEN** external delivery succeeds but the sent-state database update fails on successive ticks
- **THEN** each external attempt SHALL have been reserved in persistent state before delivery
- **AND** no more than three external attempts SHALL occur before the batch becomes failed
- **AND** an attempt reservation failure SHALL prevent external delivery entirely
- **AND** a Busy outcome SHALL release its reservation without consuming an attempt

#### Scenario: Persisting analysis results repeatedly fails

- **WHEN** the analyzer returns skip but the ignored-state update repeatedly fails
- **THEN** each analyzer call SHALL have consumed a persistent analysis attempt before the call
- **AND** no more than three analyzer calls SHALL occur for that batch, including across restarts

#### Scenario: Old or misrouted suggestion is suppressed

- **WHEN** an unsent batch is older than twenty-four hours, its captured home destination differs from current settings, or its source chat is no longer whitelisted
- **THEN** it becomes expired without sending a notification

#### Scenario: Terminal retention prevents old replay

- **WHEN** terminal batches older than thirty days are pruned
- **THEN** their source ownership is pruned in the same operation
- **AND** those source messages remain ineligible because they exceed the twenty-four-hour selection window


<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->

---
### Requirement: Serialized delivery to the operator home

Brain SHALL provide a narrow Advice delivery entry accepting a saved suggestion and its home destination and returning Delivered(message_id), Busy, or Failed. It SHALL use the existing main-session serialization and create or restore the main session when absent. It SHALL send one bounded notification through ChatAdapter without running a second model turn for initial delivery. The notification SHALL identify the stable Advice id and source chat, topic, and message identities and include the saved next step, clarification questions, and draft when present. Source links SHALL be included only when valid link construction is known. Only the saved operator home chat/thread SHALL receive the notification. The full analysis SHALL remain persisted even when notification formatting truncates displayed text.

#### Scenario: Suggestion arrives without a live session

- **WHEN** a ready suggestion exists and no main session is live
- **THEN** Brain establishes the session and sends the suggestion without waiting for a new user message
- **AND** the resulting platform message id and sent state are saved

#### Scenario: Long suggestion fits platform limits

- **WHEN** a saved suggestion exceeds the adapter message length limit after adding references
- **THEN** the sent notification fits that limit, preserves the Advice id and source identity, and marks omitted display text
- **AND** the full saved analysis remains available for a direct reply


<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->

---
### Requirement: Direct replies restore discussion context

On an ordinary operator message replying to a delivered suggestion, Brain SHALL match the incoming conversation id, normalized thread id, and reply_to_message_id to the persisted Advice delivery. On an exact match it SHALL add the saved analysis and bounded source snapshot as external reference context to that user turn. It SHALL use the existing conversation session for the discussion, including after process restart or session replacement. Without a retained exact match it SHALL use normal message handling and SHALL NOT guess among multiple suggestions. Advice input SHALL NOT itself authorize external writes or replies.

#### Scenario: Direct reply after restart

- **WHEN** the operator replies to a retained suggestion after telebrain restarts or recreates its Brain session
- **THEN** the model receives that suggestion and its saved source context with the new user message

#### Scenario: Reply in another conversation cannot resolve Advice

- **WHEN** reply_to_message_id matches a saved message id but conversation id or topic differs
- **THEN** no Advice source context is attached

#### Scenario: Unrelated or pruned reply uses normal conversation

- **WHEN** a message has no matching retained Advice delivery
- **THEN** normal Brain handling continues without attaching an arbitrary suggestion

<!-- @trace
source: inbox-proactive-advice
updated: 2026-11-06
code:
  - README.md
  - src/db/schema.sql
  - src/brain.rs
  - src/db/settings.rs
  - src/settings/handlers.rs
  - src/config.rs
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/db/store.rs
  - src/inbox/advice_agent.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/settings/page.html
  - src/inbox/runtime.rs
  - src/inbox/advice_store.rs
-->