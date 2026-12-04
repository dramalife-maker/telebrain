# advice-discussion-session Specification

## Purpose

Each sent inbox advice is discussed in a brain session of its own: routing of console and Telegram discussion messages, opening and resuming that session, concurrency, context and permissions.

## Requirements

### Requirement: Each advice discussion has its own brain session

Every message that discusses a sent advice SHALL be answered in a brain session that belongs to that advice only: a message posted from the console discussion panel of the advice, and a Telegram message in the home conversation that replies to the advice message or to one of its recorded discussion messages. Such a message SHALL NOT be given to the session of the home conversation. The answer SHALL still be sent in the home conversation as a reply to the message that started the turn and SHALL be recorded as a brain message of that advice.

#### Scenario: Console message goes to the advice session

- **GIVEN** advice `#12` is sent
- **WHEN** the operator posts a message in the discussion panel of `#12`
- **THEN** the session of `#12` answers it
- **AND** the session of the home conversation receives no turn

#### Scenario: Telegram reply goes to the advice session

- **GIVEN** the operator discussed `#12` from the console before
- **WHEN** the operator replies in Telegram to the latest brain message of `#12`
- **THEN** the same session of `#12` answers it, with the earlier turns of `#12` in its context


<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->

---
### Requirement: Advice sessions resume across turns and restarts

After each turn the agent and the agent session id of the advice session SHALL be stored for that advice, at most one record per advice. The next turn of the advice SHALL resume that agent session, also after telebrain restarts. A new session SHALL be opened with the configured brain agent, replacing the record, when the advice has no record, when the recorded agent is no longer an enabled agent, or when resuming fails. A resolved advice SHALL NOT resume its record. The live agent process of an advice session SHALL be closed when its turn ends. The record SHALL be deleted with the advice.

#### Scenario: Second turn resumes

- **GIVEN** the first turn of `#12` ended with agent `claude-code` and session `s-1`
- **WHEN** the operator sends another message to `#12`
- **THEN** the turn resumes session `s-1` with agent `claude-code`

#### Scenario: Disabled recorded agent

- **GIVEN** the record of `#12` names agent `cursor`, which is no longer enabled, and the brain agent is `claude-code`
- **WHEN** the operator sends a message to `#12`
- **THEN** a new session is opened with `claude-code` and the record of `#12` names `claude-code` afterwards

#### Scenario: No idle process after the turn

- **WHEN** a turn of `#12` ends
- **THEN** no agent process of the session of `#12` keeps running


<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->

---
### Requirement: Advice sessions answer concurrently

Turns of different advice SHALL run at the same time without a limit on their number, and a turn of an advice SHALL NOT wait for a turn of the home conversation, nor the home conversation for it. Messages of the same advice SHALL be answered one after another. The reply an advice turn queues with `send_message` SHALL be delivered by that turn only, and a reply queued by a concurrent turn of the home conversation or of another advice SHALL NOT be taken by it.

#### Scenario: Two advice at once

- **GIVEN** the turn of `#12` is still running
- **WHEN** the operator sends a message to `#15`
- **THEN** the turn of `#15` starts and can finish before the turn of `#12`

#### Scenario: Home conversation is not blocked

- **GIVEN** the turn of `#12` is still running
- **WHEN** a message arrives in the home conversation that replies to no advice
- **THEN** the home session answers it without waiting for `#12`

#### Scenario: Replies do not cross

- **GIVEN** the turn of `#12` and a turn of the home conversation run at the same time and each queues a reply with `send_message`
- **THEN** the reply of `#12` is recorded in the discussion of `#12` and the reply of the home turn is delivered to the home conversation

#### Scenario: Same advice in order

- **WHEN** two messages are sent to `#12` before the first is answered
- **THEN** the second turn starts after the first has ended


<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->

---
### Requirement: Advice sessions start without home context

A new advice session SHALL NOT receive the briefing, the memories, the summary or the recorded system prompt of the home conversation; its working directory SHALL be the home of its agent, as for every conversation session in `agent-session-home`, and it SHALL receive the accessible project list and memory file prompt defined there. Every turn SHALL carry the advice note of that advice.

#### Scenario: New session gets no memories

- **GIVEN** the home conversation has memories and a summary
- **WHEN** the first turn of `#12` opens its session
- **THEN** the session receives no briefing, memory or summary prompt

#### Scenario: Advice session works in the agent home

- **GIVEN** the brain agent `test` has id `7` and no custom home
- **WHEN** the first turn of `#12` opens its session
- **THEN** its working directory is the default home of agent `7`


<!-- @trace
source: 02-agent-session-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - PRODUCT.md
  - README.md
  - cmd/rdbms/migrate/files/1796312000_drop_project_binding.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire_gen.go
  - database/repository/project.go
  - database/repository/session.go
  - domain/agent/agent.go
  - domain/chat/preflight.go
  - domain/command/command.go
  - domain/command/usage.txt
  - domain/session/session.go
  - domain/settings/default_briefing.txt
  - scripts/test-views.cjs
  - services/agent/acp/ask.go
  - services/agent/acp/backend.go
  - services/brain/access.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/gate.go
  - services/brain/home.go
  - services/brain/topic.go
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/index.html
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/data/sessions.js
tests:
  - cmd/rdbms/migrate/drop_project_binding_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/batch6_helpers_test.go
  - contract-tests/permission_gate_test.go
  - services/agent/acp/ask_internal_test.go
  - services/brain/access_note_test.go
  - services/brain/advice_test.go
  - services/brain/attachment_test.go
  - services/brain/brain_test.go
  - services/brain/home_gate_test.go
  - services/brain/home_test.go
-->

---
### Requirement: Advice sessions have the permissions of the home conversation

An advice session SHALL be opened with the same agent launch, permission gate and MCP servers as a session of the home conversation that is not bound to a project: it SHALL be able to read and write files, run commands, use every telebrain MCP tool and every MCP server the agent itself is configured with, under the same rules as that home session. It SHALL NOT use the read-only discussion gate, SHALL NOT be switched to asking before every tool, and SHALL NOT require an agent that passes the gated-backend check. Turns that analyse or re-evaluate advice SHALL keep their isolated rules unchanged.

#### Scenario: Discussion can edit a file

- **WHEN** a turn of `#12` asks to edit a file that the home session may edit
- **THEN** the request is decided as it would be in the home session, and no audit entry for an advice discussion refusal is written

#### Scenario: Cursor can discuss

- **GIVEN** the brain agent uses a cursor provider
- **WHEN** the operator sends a message to `#12`
- **THEN** the session of `#12` answers it instead of refusing with the gated-agent error

#### Scenario: Analysis stays isolated

- **WHEN** an advice analysis turn runs
- **THEN** it runs isolated as before, with every tool refused

<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->