# contract-tests Specification

## Purpose

Defines a black-box contract test suite, written in Go, that drives a built telebrain executable only through its external interfaces with fake external services, so the same scenarios verify the Rust implementation and any reimplementation.

## Requirements

### Requirement: Contract test suite execution

The repository SHALL contain a Go module in `contract-tests/` whose tests run with `go test ./...` from that directory against the executable named by the environment variable `TELEBRAIN_BIN`. When `TELEBRAIN_BIN` is unset the tests SHALL fail with a message explaining how to set it. Each test SHALL start its own executable instance in a fresh temporary directory with an empty database, SHALL interact with it only through HTTP, MCP, the fake Telegram Bot API and the fake agent, and SHALL stop the instance and remove the directory when it ends. Tests SHALL NOT read or modify any database other than their own temporary one, and SHALL NOT contact the real Telegram API or any network host other than loopback. `contract-tests/README.md` SHALL describe how to build the executable and run the suite.

#### Scenario: Missing binary path

- **WHEN** `go test ./...` runs without `TELEBRAIN_BIN`
- **THEN** the tests fail with a message naming `TELEBRAIN_BIN`

#### Scenario: Isolated instances

- **WHEN** two tests run
- **THEN** each uses its own temporary directory, database and port, and both directories are removed afterwards


<!-- @trace
source: contract-tests-foundation
updated: 2026-11-20
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/go.mod
  - contract-tests/harness/bin.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - contract-tests/internal/mcpclient/client.go
  - contract-tests/internal/sse/sse.go
tests:
  - contract-tests/events_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/hostguard_test.go
  - contract-tests/main_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/startup_test.go
  - contract-tests/telegram_test.go
  - contract-tests/todos_api_test.go
-->

---
### Requirement: Fake external services

The suite SHALL provide a fake Telegram Bot API reached through `TELEBRAIN_TELEGRAM_API_URL` that answers the requests telebrain makes at startup and during conversations, lets a test inject a user message or callback for a given chat and user, and records every request the bot sends. It SHALL provide a fake agent executable speaking ACP over stdio that follows a per-test script of actions, including replying with text and calling a telebrain MCP tool through the MCP server passed at session creation, and records the prompts it receives. The fake agent SHALL be selected through the agent configuration saved by `PUT /settings/api/config`.

#### Scenario: Fake agent calls an MCP tool

- **GIVEN** a script telling the fake agent to call `send_message` with text `pong`
- **WHEN** an allowed user sends `ping` through the fake Bot API
- **THEN** the fake agent records a prompt containing `ping` and the fake Bot API records text `pong` delivered to the same chat, as a `sendMessage` or as an `editMessageText` of the placeholder message the bot sent earlier


<!-- @trace
source: contract-tests-foundation
updated: 2026-11-20
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/go.mod
  - contract-tests/harness/bin.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - contract-tests/internal/mcpclient/client.go
  - contract-tests/internal/sse/sse.go
tests:
  - contract-tests/events_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/hostguard_test.go
  - contract-tests/main_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/startup_test.go
  - contract-tests/telegram_test.go
  - contract-tests/todos_api_test.go
-->

---
### Requirement: First scenario batch

The suite SHALL include passing tests against the Rust executable for: reaching running mode through the settings API from an empty database; creating, listing, updating and completing a todo through `/api/todos`; adding, updating and completing a todo through the MCP todo tools with the result beginning with the confirmation card first line; receiving a `todos` event on `/api/events` after a todo is created through MCP; rejecting an API request whose Host header fails the same-origin check; a Telegram round trip from an allowed user to the agent and back; and ignoring a message from a user outside the allowed list. Each test SHALL name, in its function name or a comment, the `openspec/specs` capability and Requirement it verifies.

#### Scenario: Suite is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every test passes both times

#### Scenario: Disallowed user is ignored

- **WHEN** a user outside the allowed list sends a message through the fake Bot API
- **THEN** the fake agent receives no prompt and the bot sends no reply to that chat

<!-- @trace
source: contract-tests-foundation
updated: 2026-11-20
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/go.mod
  - contract-tests/harness/bin.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - contract-tests/internal/mcpclient/client.go
  - contract-tests/internal/sse/sse.go
tests:
  - contract-tests/events_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/hostguard_test.go
  - contract-tests/main_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/startup_test.go
  - contract-tests/telegram_test.go
  - contract-tests/todos_api_test.go
-->

---
### Requirement: Second scenario batch for commands, memory and session summaries

The suite SHALL include tests that pass against the Rust executable, run twice, for these Requirements: `chat-allowlist` "Only the configured admin can trigger slash commands"; `brain-session-reload` "User can force-reload the brain session via slash command" and "Help lists the reset command"; `explicit-long-term-memory` "User can manage memories via /remember", "Brain can manage memories via MCP tools", "New main-chat sessions receive the memory list after briefing", "Memory writes enforce size limits" and "Memory entries carry a chat/thread scope"; and `session-reset-summary` "Main-chat session is summarized before TTL or reset close", "Summary failures do not block close or clear prior summary" and "Fresh main-chat sessions receive the stored summary after briefing". Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. The fake agent SHALL be extended only as needed to drive and observe these scenarios, such as answering a summary request and recording the briefing, memory list and summary each session receives. The first batch SHALL keep passing against the Rust executable.

#### Scenario: Non-admin slash command is ignored

- **GIVEN** an allowed chat whose configured admin is user 1
- **WHEN** allowed user 2 sends `/reset` through the fake Bot API
- **THEN** the agent session is not reloaded and the command is not handled as a command

#### Scenario: Reset reloads with summary and memories

- **GIVEN** a main-chat session that has exchanged one message and one stored memory
- **WHEN** the admin sends `/reset` and the fake agent answers the summary request with `上次在談報價`
- **THEN** the next message opens a new agent session whose received context contains the briefing, the memory list and `上次在談報價`

#### Scenario: Memory size limit

- **WHEN** the brain calls `memory_add` with content longer than the configured limit
- **THEN** the tool returns the size-limit error and no memory is stored

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first and second batch test passes both times

<!-- @trace
source: contract-tests-batch2
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch2_helpers_test.go
  - contract-tests/commands_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/memory_test.go
  - contract-tests/summary_test.go
-->

---
### Requirement: Third scenario batch for session resume, agent switch and memory notifications

The suite SHALL include tests that pass against the Rust executable, run twice, for these Requirements: `session-persistence` "Sessions resume passively, not eagerly on startup" and "A failed resume falls back to opening a fresh session silently"; `switch-agent` "/agent switches the current chat or topic session to a named enabled agent", "Invalid or missing /agent name is rejected without mutating the session" and "Successful /agent summarizes the live session then injects the stored summary"; `session-reset-summary` "Agent switch summarizes any live session key before close" and "Agent-switch rebuilt sessions receive the stored summary"; and `explicit-long-term-memory` "Successful add notifies a live main-chat session when present" and "Successful update notifies a live main-chat session when present". Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. The fake agent SHALL be extended only as needed to drive and observe these scenarios, such as answering or failing `session/resume` and recording which session ids were resumed. The harness SHALL be able to restart the executable on the same database and to configure more than one agent. The first and second batches SHALL keep passing against the Rust executable.

#### Scenario: Restart resumes only on demand

- **GIVEN** a main-chat session that exchanged one message, after which the executable is restarted on the same database
- **WHEN** no message arrives for 2 seconds after startup
- **THEN** the fake agent receives no `session/resume`
- **AND** the next message to that chat makes the fake agent receive `session/resume` with the stored session id and no new briefing

#### Scenario: Failed resume opens a fresh session silently

- **GIVEN** a stored session and a fake agent that fails `session/resume`
- **WHEN** a message arrives for that chat
- **THEN** a new agent session receives the briefing and the message is answered
- **AND** the fake Bot API receives no message saying prior context was lost

#### Scenario: Agent switch carries the summary

- **GIVEN** two enabled agents `a1` and `a2` and a live main-chat session on `a1`
- **WHEN** the admin sends `/agent a2` and the fake agent answers the summary request with `上次在談報價`
- **THEN** the next message opens a session on `a2` whose received context contains `上次在談報價`

#### Scenario: Memory add notifies the live main chat

- **GIVEN** a live main-chat session
- **WHEN** the brain calls `memory_add` with global content `喜歡簡短回覆`
- **THEN** that session receives a silent prompt containing `喜歡簡短回覆`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first, second and third batch test passes both times

<!-- @trace
source: contract-tests-batch3
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/agent_switch_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/memory_notify_test.go
  - contract-tests/session_persistence_test.go
-->

---
### Requirement: Fourth scenario batch for topic, project and system prompt commands

The suite SHALL include tests that pass against the Rust executable, run twice, for every Requirement of `close-topic-command`, `switch-project` and `session-system-prompt`, and for these `task-project-routing` Requirements: "/task extracts a matching project and a condensed title from free text", "Unmatched or failed extraction falls back to pre-existing /task behavior", "A matched project determines the new session's working directory and is persisted", "/task auto-executes the original description in the newly opened session", "/task can select which agent executes the new topic's session" and "An invalid or disabled --agent name is rejected without opening a topic". Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. The fake Bot API, fake agent and harness SHALL be extended only as needed to drive and observe these scenarios, such as creating and closing forum topics, configuring enabled projects, scripting the `/task` extraction reply and recording each session's working directory. The first to third batches SHALL keep passing against the Rust executable.

#### Scenario: /task opens a project topic and runs the description

- **GIVEN** an enabled project `alpha` and a fake agent that extracts project `alpha` and title `修登入`
- **WHEN** the admin sends `/task 幫 alpha 修登入頁的錯誤`
- **THEN** the fake Bot API receives a forum topic creation titled with `修登入`
- **AND** a new agent session opens with the working directory of `alpha` and receives the original description

#### Scenario: /close refuses the home thread

- **GIVEN** a configured home thread
- **WHEN** the admin sends `/close` in the home thread
- **THEN** the topic is not closed and the reply matches the Rust refusal text

#### Scenario: /project switch keeps the agent

- **GIVEN** a topic session on agent `a1` bound to project `alpha`
- **WHEN** the admin sends `/project switch beta`
- **THEN** the session is bound to `beta` and still uses agent `a1`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to fourth batch test passes both times

<!-- @trace
source: contract-tests-batch4
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch4_helpers_test.go
  - contract-tests/close_topic_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/project_system_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: Fifth scenario batch for schedules

The suite SHALL include tests that pass against the Rust executable, run twice, for the `schedule-management` Requirements listed in the `contract-tests-batch5` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. Trigger behavior SHALL be verified through `schedule_execute` where the Requirement allows it; a time-driven trigger test SHALL be included only if it completes within 90 seconds, otherwise its omission SHALL be recorded in the README. The harness and fakes SHALL be extended only as needed. The first to fourth batches SHALL keep passing against the Rust executable.

#### Scenario: Static schedule sends its content verbatim

- **GIVEN** an active static schedule for the home chat with content `記得喝水`
- **WHEN** the brain calls `schedule_execute` for it
- **THEN** the fake Bot API receives a message to the home chat whose text is exactly `記得喝水`
- **AND** the schedule's lifecycle fields are not advanced

#### Scenario: Invalid schedule is rejected

- **WHEN** the brain calls `schedule_add` with an invalid rule
- **THEN** the tool returns the Rust validation error and no schedule is stored

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to fifth batch test passes both times

<!-- @trace
source: contract-tests-batch5
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/harness/schedule.go
tests:
  - contract-tests/batch5_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/schedule_data_test.go
  - contract-tests/schedule_exec_test.go
-->

---
### Requirement: Sixth scenario batch for project permissions, resume and catalog

The suite SHALL include tests that pass against the Rust executable, run twice, for the `task-project-routing` and `desktop-project-catalog` Requirements and the `/project list`, `/project add`, `/project writable` and `/project remove` commands listed in the `contract-tests-batch6` proposal. Each test SHALL name the capability and Requirement or command it verifies and SHALL follow the scenarios written in `openspec/specs` and the Rust replies. The fake agent SHALL be able to send scripted permission requests with a given kind and title and record the decision it receives. The first to fifth batches SHALL keep passing against the Rust executable.

#### Scenario: Read-only project denies write

- **GIVEN** a topic session bound to a project with `writable` false
- **WHEN** the fake agent requests permission for a non-whitelisted `edit` action
- **THEN** the fake agent receives a rejection and an audit log entry is recorded

#### Scenario: Read-only project allows execute

- **GIVEN** a topic session bound to a project with `writable` false
- **WHEN** the fake agent requests permission for a non-whitelisted `execute` action
- **THEN** the fake agent receives an approval

#### Scenario: Resume uses the persisted project path

- **GIVEN** a stored topic session bound to project `alpha`, after which the executable is restarted
- **WHEN** a message arrives in that topic
- **THEN** the fake agent receives `session/resume` with the working directory of `alpha`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to sixth batch test passes both times

<!-- @trace
source: contract-tests-batch6
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/audit.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch6_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/permission_gate_test.go
  - contract-tests/project_catalog_test.go
  - contract-tests/resume_rederive_test.go
-->

---
### Requirement: Seventh scenario batch for attachments and todo sync

The suite SHALL include tests that pass against the Rust executable, run twice, for the `telegram-document-upload`, `doc-download-cleanup`, `todo-sync-connectors`, `todo-connector-params` and `todo-sync` Requirements listed in the `contract-tests-batch7` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written in `openspec/specs`. The fake Bot API SHALL serve `getFile` and file downloads, and a fake external MCP server SHALL record tool calls and their arguments and return scripted results. Time-driven behavior SHALL be triggered through manual APIs or shortened intervals; a test that cannot complete within 90 seconds SHALL be omitted and recorded in the README. The first to sixth batches SHALL keep passing against the Rust executable.

#### Scenario: Document is stored and announced to the agent

- **GIVEN** the fake Bot API serves a document `report.pdf`
- **WHEN** an allowed user sends that document with caption `幫我看`
- **THEN** the file is stored under the Rust naming rule and the agent prompt contains the attachment notice and `幫我看`

#### Scenario: Sync pushes a todo through the connector

- **GIVEN** an enabled connector pointing to the fake MCP server whose `create_tool` returns an external id `EXT-1`
- **WHEN** a todo routed to that connector is created and a sync run is triggered
- **THEN** the fake MCP server receives the `create_tool` call with the rendered arguments and the todo's sync link stores `EXT-1`

#### Scenario: Missing required parameter holds the push

- **GIVEN** a connector with a required parameter that the todo does not provide
- **WHEN** a sync run is triggered
- **THEN** the fake MCP server receives no call for that todo and its sync status reports the missing parameter

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to seventh batch test passes both times

<!-- @trace
source: contract-tests-batch7
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/fakemcp.go
tests:
  - contract-tests/batch7_helpers_test.go
  - contract-tests/document_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
-->

---
### Requirement: Command replies are captured without background-turn interference

Test helpers that capture the reply to a slash command SHALL take the first `sendMessage` to the same chat and thread sent after the command, and SHALL NOT treat an `editMessageText` from an earlier background turn as the reply. The affected tests SHALL keep passing against both the Rust and Go executables.

#### Scenario: Earlier background edit arrives after the snapshot

- **GIVEN** a previous `/task` background turn whose final placeholder edit is delayed until after the next command's snapshot
- **WHEN** the next command's reply is captured
- **THEN** the helper returns that command's own reply, not the earlier edit

#### Scenario: Deterministic ordering test

- **GIVEN** the fake Bot API delays the previous background turn's final edit until after the next command's snapshot
- **WHEN** `Test_Task_ExtractionFallback`'s reply capture runs against the Rust and Go executables
- **THEN** it passes on every run, and the same setup fails with the previous helper

<!-- @trace
source: contract-tests-helper-race
updated: 2026-11-22
tests:
  - contract-tests/batch2_helpers_test.go
  - contract-tests/command_reply_race_test.go
-->

---
### Requirement: Eighth scenario batch for inbox capture, digest and API

The suite SHALL include tests that pass against the Rust executable, run twice, for the `inbox-capture`, `inbox-whitelist-labels`, `inbox-digest`, `inbox-http-api` and `forward-fyr-label` Requirements listed in the `contract-tests-batch8` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written in `openspec/specs`. Inbox input SHALL be driven through a fake feed that follows the protocol documented for `TELEBRAIN_INBOX_TEST_FEED_URL`. Timing-dependent behavior SHALL be driven deterministically (manual triggers, scripted feed order, configured times) rather than by repeated runs; a scenario that cannot be made deterministic within 90 seconds SHALL be omitted and recorded in the README. The first to seventh batches SHALL keep passing against the Rust executable.

#### Scenario: Whitelisted group mention is captured

- **GIVEN** the inbox is enabled with group `-100777` whitelisted and the fake feed reports the operator identity
- **WHEN** the feed sends a message in that group that mentions the operator, followed by one that does not
- **THEN** only the mentioning message is appended to that chat's JSONL, with the chat title stored

#### Scenario: Digest asks for confirmation before adding a todo

- **GIVEN** a captured unreplied request and a fake agent whose classifier marks it as a todo candidate
- **WHEN** the digest is triggered through MCP
- **THEN** the fake Bot API receives a confirmation message to the home with confirm buttons, and no todo is created until the confirm callback arrives

#### Scenario: Inbox listing API

- **WHEN** a client calls the inbox listing API after the digest produced a candidate
- **THEN** the candidate is listed with the fields and status defined by `inbox-http-api`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to eighth batch test passes both times

<!-- @trace
source: contract-tests-batch8
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/fakefeed.go
  - contract-tests/harness/inbox.go
  - contract-tests/harness/instance.go
tests:
  - contract-tests/batch8_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_api_test.go
  - contract-tests/inbox_capture_test.go
  - contract-tests/inbox_digest_test.go
-->

---
### Requirement: Ninth scenario batch for proactive advice, advice discussion and todo destination

The suite SHALL include tests that pass against the Rust executable, run twice, for the `inbox-proactive-advice` (except the MTProto topic lookup), `inbox-advice-thread` and `inbox-todo-destination` Requirements listed in the `contract-tests-batch9` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written in `openspec/specs`. Inbox input SHALL be driven through the fake inbox feed. Retries, expiry and re-evaluation SHALL be driven deterministically (scripted agent answers, scripted failures, configured times or manual triggers) rather than by repeated runs; a scenario that cannot be made deterministic within 90 seconds SHALL be omitted and recorded in the README. The first to eighth batches SHALL keep passing against the Rust executable.

#### Scenario: Advice is delivered once to the home

- **GIVEN** proactive advice is enabled and a whitelisted chat receives a request-like message through the fake feed
- **WHEN** the fake agent's analysis returns one suggestion
- **THEN** the fake Bot API receives exactly one advice message to the home with its source label

#### Scenario: Operator reply resolves the advice

- **GIVEN** a sent advice for a source chat
- **WHEN** the operator's outbound reply arrives through the feed and the fake agent's re-evaluation marks it resolved
- **THEN** the advice leaves the inbox listing as resolved

#### Scenario: mcp_agent destination

- **GIVEN** the todo destination is `mcp_agent` pointing to a fake MCP server
- **WHEN** an advice is added to todos
- **THEN** the fake MCP server receives the create call with the record id marker and the advice stores the returned reference

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to ninth batch test passes both times

<!-- @trace
source: contract-tests-batch9
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/fakefeed.go
  - contract-tests/harness/inbox.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_thread_test.go
  - contract-tests/inbox_digest_test.go
  - contract-tests/inbox_todo_destination_test.go
-->

---
### Requirement: Tenth scenario batch for heartbeat, followups, datetime, project tools and send_file

The suite SHALL include tests that pass against the Rust executable, run twice, for every Requirement of `heartbeat`, `heartbeat-checklist-tools`, `async-mcp-followup` and `datetime-tools`, for `agent-reply-channel` "send_file accepts only files inside registered projects", and for the MCP tools `project_list` and `project_propose` as implemented by the Rust executable. Each test SHALL name the capability and Requirement or tool it verifies. Heartbeat and followup timing SHALL be driven deterministically through short configured intervals, configured active hours and scripted agent answers rather than repeated runs; a scenario that cannot complete deterministically within 90 seconds SHALL be omitted and recorded in the README. Tests SHALL NOT depend on the wall-clock time of day. The first to ninth batches SHALL keep passing against the Rust executable.

#### Scenario: HEARTBEAT_OK is suppressed

- **GIVEN** a heartbeat interval short enough for the test and a non-empty `HEARTBEAT.md`
- **WHEN** the heartbeat fires and the fake agent answers `HEARTBEAT_OK`
- **THEN** the main session receives the heartbeat prompt and the fake Bot API receives no message

#### Scenario: Followup completes with the final result only

- **GIVEN** the brain created a followup due immediately
- **WHEN** the short-lived agent completes it with a final result
- **THEN** the resident brain receives one notice containing only the final result

#### Scenario: send_file outside projects is rejected

- **WHEN** the brain calls `send_file` with a path outside every registered project
- **THEN** the tool returns the Rust error and no file is sent

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to tenth batch test passes both times

<!-- @trace
source: contract-tests-batch10
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/heartbeat.go
tests:
  - contract-tests/batch10_helpers_test.go
  - contract-tests/datetime_test.go
  - contract-tests/followup_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/heartbeat_test.go
  - contract-tests/heartbeat_tools_test.go
  - contract-tests/project_tools_test.go
  - contract-tests/send_file_test.go
-->

---
### Requirement: Timer-driven scenarios use tick triggers

Contract tests for heartbeat and proactive advice SHALL drive ticks through the test tick trigger routes instead of waiting for background timers: positive scenarios SHALL assert right after the triggered tick returns, and negative scenarios SHALL assert on the returned skip outcome together with the absence of side effects. These tests SHALL keep passing against the Rust executable, and none of them SHALL wait for a background timer interval.

#### Scenario: Negative heartbeat scenario without waiting

- **GIVEN** heartbeat is disabled
- **WHEN** the test triggers one heartbeat tick
- **THEN** the tick reports a skip and the fake agent and fake Bot API received nothing, without the test waiting for any interval

<!-- @trace
source: test-tick-triggers
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/harness/bin.go
  - contract-tests/harness/heartbeat.go
  - contract-tests/harness/instance.go
  - src/heartbeat.rs
  - src/lib.rs
  - src/main.rs
  - src/settings/handlers.rs
  - src/settings/mod.rs
tests:
  - contract-tests/heartbeat_test.go
  - contract-tests/inbox_advice_test.go
  - src/test_ticks.rs
-->

---
### Requirement: Eleventh scenario batch for console APIs, drafts, suggestions and kiro

The suite SHALL include tests that pass against the Rust executable, run twice, for the Requirements and routes listed in the `contract-tests-batch11` proposal: the `daily-planning` calendar and active agent work APIs and any uncovered todo API scenarios, the `console-changelog` API, the `profile-model-catalog` model list and toggle APIs, the `/api/brain` route and `brain-briefing-settings`, `/settings/api/check-port`, schedule draft from a sentence, AI-suggested connector settings, and the `mytodo_*` tool names of `kiro-acp-brain`. Each test SHALL name the capability and Requirement or route it verifies. Agent-dependent scenarios SHALL use scripted fake agent answers. Tests SHALL NOT depend on the wall-clock time of day. The first to tenth batches SHALL keep passing against the Rust executable.

#### Scenario: Calendar API

- **GIVEN** todos and schedules within a requested month
- **WHEN** a client calls `GET /api/calendar` for that month
- **THEN** the response contains the entries with the fields defined by `daily-planning`

#### Scenario: Schedule draft from a sentence

- **GIVEN** a fake agent scripted to extract a daily 09:00 static schedule
- **WHEN** a client posts the sentence to `/api/schedules/draft`
- **THEN** the response contains the draft fields and no schedule is stored

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to eleventh batch test passes both times


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Task extraction fallback is verified deterministically

The suite SHALL include a deterministic test that reproduces the timing which made `Test_Task_ExtractionFallback` fail intermittently, by controlling fake agent delays or fake Bot API message order, and that test SHALL fail before the fix and pass after it. When `Test_Task_ExtractionFallback` fails, it SHALL print the ordered requests received by the fake Bot API and the prompts received by the fake agent.

#### Scenario: Reproduced timing

- **GIVEN** the fake services are scripted to produce the identified ordering
- **WHEN** the deterministic test runs before the fix
- **THEN** it fails every time, and after the fix it passes every time

<!-- @trace
source: task-extraction-flake-repro
updated: 2026-11-25
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/timeline.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: make contract-test builds and runs the suite

`make contract-test` SHALL build the executable with the workspace settings and then run the contract tests with `GOWORK=off` against that executable, so that one command runs the whole suite from a clean checkout.

#### Scenario: One command runs the suite

- **WHEN** `make contract-test` runs in the repository root
- **THEN** the build succeeds and the contract tests run against `telebrain.exe` built by that command

<!-- @trace
source: contract-test-make-target
updated: 2026-12-02
code:
  - Makefile
-->