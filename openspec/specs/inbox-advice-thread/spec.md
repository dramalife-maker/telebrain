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

`POST /api/inbox/advice/{id}/messages` with `text` of 1 to 4000 characters after trimming SHALL make the bot send `（控制台）<text>` in the home topic as a reply to the latest recorded discussion message with a Telegram id, or to the advice message when there is none, record it as a `user` message from `console`, queue the text to the brain like a Telegram message replying to that bot message, and return HTTP 202 with the message id. The queued message SHALL NOT be recorded twice. When the bot send fails the response SHALL be HTTP 502 and nothing SHALL be recorded or queued. An unknown advice SHALL return HTTP 404, an advice that is not `sent` HTTP 400, and an unavailable runtime HTTP 503.

#### Scenario: Message from the panel

- **GIVEN** advice 20 whose latest discussion message is 520
- **WHEN** the panel posts `舊版週五可以先給`
- **THEN** the bot sends `（控制台）舊版週五可以先給` replying to 520
- **AND** the brain receives the text and its answer replies to the bot message

#### Scenario: Send failure

- **WHEN** the bot send fails
- **THEN** the response is HTTP 502 and the brain receives nothing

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

`GET /api/inbox/advice/{id}/thread` SHALL return the discussion messages oldest first with id, role, text, source and time in UTC, the pending proposal or null, the answered questions by index, the current reply draft, and whether the home session is busy. An unknown advice SHALL return HTTP 404.

#### Scenario: Thread after a proposal

- **GIVEN** advice 20 with two recorded messages and a pending proposal
- **WHEN** the panel requests `GET /api/inbox/advice/20/thread`
- **THEN** the response lists both messages in order and includes the proposal

---
### Requirement: Read-only project access during advice discussion turns

While the brain answers a message that belongs to an advice discussion in a session not bound to a project, the prompt of that turn SHALL list the enabled projects with their folders and state that they may be read but not changed, or state that no project can be read when none is enabled, for every brain agent profile. When the brain agent asks permission during that turn, the gate SHALL allow file read, search and listing requests only when every requested path, after normalization, lies inside the folder of an enabled project, and SHALL deny and write an audit entry for requests that write, edit, delete or execute, read outside every enabled project folder, or whose paths cannot be determined. Allowlisted MCP tools SHALL stay allowed. Requests from agents that do not ask permission are not checked by the gate. Outside advice discussion turns the gate and prompt SHALL behave as before.

#### Scenario: Read inside an enabled project

- **GIVEN** enabled project `crm` at `E:\work\crm`
- **WHEN** during an advice discussion turn the brain asks to read `E:\work\crm\src\rank.ts`
- **THEN** the request is allowed

#### Scenario: Write is denied

- **WHEN** during an advice discussion turn the brain asks to edit `E:\work\crm\src\rank.ts`
- **THEN** the request is denied and an audit entry is written

#### Scenario: Similar path prefix is outside

- **GIVEN** enabled project `crm` at `E:\work\crm`
- **WHEN** during an advice discussion turn the brain asks to read `E:\work\crm-old\notes.md`
- **THEN** the request is denied

#### Scenario: Ordinary turn unchanged

- **WHEN** outside an advice discussion turn the brain sends any permission request
- **THEN** the gate decides as it did before this change

#### Scenario: Every profile is told

- **GIVEN** the brain agent profile is `cursor`
- **WHEN** the brain answers an advice discussion message
- **THEN** the prompt lists the readable enabled projects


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