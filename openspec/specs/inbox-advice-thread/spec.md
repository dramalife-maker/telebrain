# inbox-advice-thread Specification

## Purpose

Recording inbox advice discussions as one thread shared by Telegram and the control panel, letting the brain propose a new reply draft and mark answered questions, and exposing the thread through the settings API.

## Requirements

### Requirement: Advice discussion membership and recording

A user message SHALL belong to an advice discussion when it replies to the delivered advice message or to a message already recorded in that discussion. The system SHALL record each such user message and the brain answer to it in `inbox_advice_messages` with the advice id, role `user` or `brain`, text, source `telegram` or `console`, chat, topic, Telegram message id and time. The brain answer to a discussion message SHALL be sent as a Telegram reply to that message. A message that replies to neither SHALL NOT be recorded. A failure to record SHALL be logged and SHALL NOT affect the Telegram answer.

#### Scenario: Reply chain continues

- **GIVEN** advice 20 delivered as message 500 and a recorded brain answer 520 in its discussion
- **WHEN** the operator replies to message 520 in Telegram
- **THEN** the reply is recorded for advice 20 and the brain answer replies to it

#### Scenario: Unrelated message

- **WHEN** the operator sends a message in the home topic that replies to no discussion message
- **THEN** nothing is recorded in `inbox_advice_messages`

---
### Requirement: Send a discussion message from the panel

`POST /api/inbox/advice/{id}/messages` with `text` of 1 to 4000 characters after trimming SHALL make the bot send `（控制台）<text>` in the home topic as a reply to the latest recorded discussion message with a Telegram id, or to the advice message when there is none, record it as a `user` message from `console`, give the text to the session of that advice, and return HTTP 202 with the message id. The message SHALL NOT be recorded twice. When the bot send fails the response SHALL be HTTP 502 and nothing SHALL be recorded or given to the brain. An unknown advice SHALL return HTTP 404, an advice that is not `sent` HTTP 400, and an unavailable runtime HTTP 503.

#### Scenario: Message from the panel

- **GIVEN** advice 20 whose latest discussion message is 520
- **WHEN** the panel posts `舊版週五可以先給`
- **THEN** the bot sends `（控制台）舊版週五可以先給` replying to 520
- **AND** the session of advice 20 receives the text and its answer replies to the bot message

#### Scenario: Send failure

- **WHEN** the bot send fails
- **THEN** the response is HTTP 502 and the brain receives nothing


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
### Requirement: Brain proposes drafts and answers

MCP SHALL expose `inbox_advice_propose` with `advice_id`, optional `reply_draft` and optional `answers` of question indexes from 0 with answers, and `inbox_advice_adopt_draft` with `advice_id`. Propose SHALL require a `sent` advice, valid indexes and at least one of the two fields; a draft SHALL replace the pending proposal and answers SHALL merge into the answered questions. Adopt SHALL write the pending draft into the advice reply draft and clear the proposal, or fail when there is none. `POST /api/inbox/advice/{id}/proposal/adopt` SHALL behave as adopt and `/discard` SHALL clear the proposal, each returning HTTP 400 when there is no proposal.

#### Scenario: Propose then adopt

- **GIVEN** advice 20 with draft `A`
- **WHEN** the brain proposes draft `B` and the panel adopts it
- **THEN** the advice reply draft is `B` and there is no pending proposal

#### Scenario: Invalid question index

- **GIVEN** advice 20 with 3 questions
- **WHEN** the brain proposes an answer for index 3
- **THEN** the tool returns an error and nothing changes

---
### Requirement: Advice thread API

`GET /api/inbox/advice/{id}/thread` SHALL return the discussion messages oldest first with id, role, text, source and time in UTC, the pending proposal or null, the answered questions by index, the current reply draft, and `busy`, which SHALL be true only while the session of that advice is answering. A busy home conversation or a busy session of another advice SHALL NOT make it true. An unknown advice SHALL return HTTP 404.

#### Scenario: Thread after a proposal

- **GIVEN** advice 20 with two recorded messages and a pending proposal
- **WHEN** the panel requests `GET /api/inbox/advice/20/thread`
- **THEN** the response lists both messages in order and includes the proposal

#### Scenario: Busy belongs to one advice

- **GIVEN** the session of advice `#12` is answering
- **WHEN** the panel requests the threads of `#12` and `#15`
- **THEN** `#12` reports `busy` true and `#15` reports `busy` false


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
### Requirement: Brain dismisses advice on request

MCP SHALL expose `inbox_advice_dismiss` with `advice_id`, applying the same dismissal as the console dismiss action so that the advice leaves the Inbox listing and remains restorable. On success it SHALL return `已略過建議 #<id>，可在收件匣的「已略過」還原。`. For an unknown id it SHALL return `錯誤：找不到建議 #<id>。` and for an advice that is not sent, already dismissed, or resolved it SHALL return `錯誤：建議 #<id> 目前無法略過。`, changing nothing in either case. The external reference note given to the brain for an advice discussion message SHALL state that when the operator explicitly asks to skip the advice, not handle it, or not record it as a todo, the brain SHALL call `inbox_advice_dismiss` for that advice id and SHALL NOT claim the advice was skipped unless the call succeeded.

#### Scenario: Operator asks to skip

- **GIVEN** advice 74 is sent and listed in the Inbox
- **WHEN** the brain calls `inbox_advice_dismiss` with advice id 74
- **THEN** the result is `已略過建議 #74，可在收件匣的「已略過」還原。`
- **AND** `GET /api/inbox` no longer lists advice 74

#### Scenario: Dismissed advice can be restored

- **GIVEN** advice 74 was dismissed through `inbox_advice_dismiss`
- **WHEN** the panel restores advice 74
- **THEN** `GET /api/inbox` lists advice 74 again

#### Scenario: Already dismissed advice

- **GIVEN** advice 74 is already dismissed
- **WHEN** the brain calls `inbox_advice_dismiss` with advice id 74
- **THEN** the result is `錯誤：建議 #74 目前無法略過。` and nothing changes

#### Scenario: Discussion note explains how to skip

- **WHEN** the operator replies to the home notification of advice 74
- **THEN** the external reference note for that turn names `inbox_advice_dismiss` and the rule not to claim a skip without a successful call

<!-- @trace
source: advice-brain-dismiss
updated: 2026-11-19
code:
  - docs/design/frontend.md
  - src/mcp/tools.rs
  - src/static/index.html
  - src/static/css/pages.css
  - src/brain.rs
  - src/static/js/settings/todo-sync.js
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Discussion note explains how to propose a draft

The external reference note given to the brain for an advice discussion message SHALL state that when the operator asks to change or update the reply draft, or answers a pending question, the brain SHALL call `inbox_advice_propose` for that advice id with the new draft in `reply_draft` or the answers in `answers`, SHALL NOT claim the draft was updated unless the call succeeded, and after success SHALL tell the operator that the new draft is proposed and can be adopted in the console with `採用新草稿`.

#### Scenario: Note names the propose tool

- **WHEN** the operator replies to the home notification of advice 184
- **THEN** the external reference note for that turn names `inbox_advice_propose` with advice id 184 and the rule not to claim a draft update without a successful call

#### Scenario: Update draft request leaves a proposal

- **GIVEN** advice 184 is sent with reply draft `A`
- **WHEN** the operator asks in its discussion to update the draft and the brain follows the note by calling `inbox_advice_propose` with draft `B`
- **THEN** `GET /api/inbox/advice/184/thread` returns a proposal with reply draft `B` and the reply draft stays `A` until adopted

<!-- @trace
source: advice-draft-propose-note
updated: 2026-12-05
code:
  - CHANGELOG.md
  - domain/inbox/advice_discussion.go
tests:
  - contract-tests/inbox_advice_thread_test.go
  - domain/inbox/advice_discussion_test.go
  - services/brain/advice_test.go
-->