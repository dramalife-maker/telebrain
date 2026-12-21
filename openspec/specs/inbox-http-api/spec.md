# inbox-http-api Specification

## Purpose

Persisted inbox candidate and advice handling state, the shared actions used by Telegram buttons and the control panel, and the settings API that lists and handles inbox items.

## Requirements

### Requirement: Digest candidates are persisted

When a digest sends its confirmation list, the system SHALL store each listed candidate in `inbox_candidates` with its chat, topic, message id, label, chat title, topic title, message date, message text truncated to 500 characters and status `pending`. A candidate already stored SHALL keep its status. When sending the confirmation list fails, no candidate SHALL be stored.

#### Scenario: Repeated digest keeps status

- **GIVEN** candidate message 9001 is stored as `dismissed`
- **WHEN** a later digest lists message 9001 again
- **THEN** its status stays `dismissed`

#### Scenario: Send failure

- **WHEN** sending the confirmation list fails
- **THEN** `inbox_candidates` gains no rows

---
### Requirement: Shared inbox actions

Adding a candidate to todos, dismissing it and restoring a dismissed candidate SHALL go through one shared implementation used by both the Telegram confirmation buttons and the settings API. Adding SHALL call the configured todo sink and, on success, mark the raw inbox record `captured` and the candidate `captured` with the todo reference. Dismissing SHALL mark both `dismissed`. Restoring SHALL apply only to a `dismissed` candidate, clear the raw record status and set the candidate to `pending`. An action on an item that is already processed SHALL report it as already processed. The Telegram button replies SHALL stay unchanged, and buttons of confirmation messages sent before candidates were stored SHALL keep working on the raw records.

#### Scenario: Handled in Telegram then on the panel

- **GIVEN** candidate 1 was added from its Telegram button
- **WHEN** the panel dismisses candidate 1
- **THEN** the response is HTTP 400 with `這則已處理過`

#### Scenario: Restore a dismissed candidate

- **GIVEN** candidate 1 is `dismissed`
- **WHEN** the panel restores it
- **THEN** candidate 1 is `pending` and its raw record has no status
- **AND** its Telegram add button can add it

---
### Requirement: Advice delivery and dismissal times

`inbox_advice_batches` SHALL record `sent_at` when an advice is delivered, `dismissed_at` when the operator dismisses it, and `resolved_at` with `resolved_by` `reeval` when re-evaluation marks it resolved or `resolved_by` `todo` when its todo is completed or cancelled. Existing resolved rows SHALL get `resolved_by` `reeval` once. Existing `sent` rows SHALL get `sent_at` from `updated_at` once. Dismissing and restoring SHALL apply only to `sent` advice without `resolved_at`; restoring SHALL clear `dismissed_at`. Re-evaluation updates SHALL NOT change `sent_at`.

#### Scenario: Backfill

- **GIVEN** a `sent` advice without `sent_at` updated at `2026-11-10 12:00:00`
- **WHEN** the database is migrated
- **THEN** its `sent_at` is `2026-11-10 12:00:00`

#### Scenario: Resolved advice cannot be dismissed

- **GIVEN** advice 20 has `resolved_at` set
- **WHEN** the panel dismisses advice 20
- **THEN** the response is HTTP 400


<!-- @trace
source: advice-follows-todo
updated: 2026-12-05
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/todo/command/create_todo.go
  - cmd/rdbms/migrate/files/1796450000_update_advice_resolved_by.go
  - cmd/rdbms/migrate/version.go
  - database/models/inbox_advice.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_todo.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_repository.go
  - domain/todo/repository.go
  - domain/todo/todo.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/planning/overview.js
tests:
  - contract-tests/inbox_advice_thread_test.go
  - contract-tests/inbox_advice_todo_test.go
  - database/repository/advice_follows_todo_test.go
  - domain/inbox/advice_discussion_test.go
  - services/brain/advice_test.go
-->

---
### Requirement: Inbox listing API

`GET /api/inbox` SHALL return `last_digest_at`, `next_digest_at`, `pending_count`, the `pending` candidates and the `sent` advice without `dismissed_at` and without `resolved_at`, each newest first, with times in UTC. Each candidate SHALL include its id, chat id, topic id, message id, label, chat title, topic title, message date, text and creation time; each advice SHALL include its id, chat title, topic title, summary, facts, next step, questions, reply draft, `sent_at`, and `todo_ref`, where the advice fields reflect the latest re-evaluation update and `todo_ref` is null until the advice has been added to todos. A pending candidate whose `(chat_id, thread_key, message_id)` is owned by an Advice batch in `ready` or `sent` status SHALL NOT be listed and SHALL NOT be counted. An item SHALL be `expired` when the candidate was created, or the advice delivered, more than 7 days ago. `pending_count` SHALL count only listed items that are not expired, and SHALL NOT count an advice whose `todo_ref` is set. `next_digest_at` SHALL be the next of `inbox.digest_times` in `scheduler.timezone`, or null when none is set. When the inbox is not running the response SHALL be `{ ok: true, enabled: false }`.

#### Scenario: Expired items are not pending

- **GIVEN** a pending candidate created 8 days ago and one created today
- **WHEN** the panel requests `GET /api/inbox`
- **THEN** both are listed, only the older is `expired`, and `pending_count` is 1

#### Scenario: Dismissed advice is hidden

- **GIVEN** a sent advice with `dismissed_at` set
- **WHEN** the panel requests `GET /api/inbox`
- **THEN** the advice is not listed

#### Scenario: Resolved advice is hidden

- **GIVEN** a sent advice with `resolved_at` set
- **WHEN** the panel requests `GET /api/inbox`
- **THEN** the advice is not listed and is not counted in `pending_count`

#### Scenario: Updated advice shows new content

- **GIVEN** advice 20 was updated by re-evaluation with next step `確認報價對象`
- **WHEN** the panel requests `GET /api/inbox`
- **THEN** advice 20 is listed with next step `確認報價對象` and its original `sent_at`

#### Scenario: Candidate surfaced by advice is hidden

- **GIVEN** pending candidate 9 has the same chat, topic, and message id as a source owned by sent advice 69
- **WHEN** the panel requests `GET /api/inbox`
- **THEN** candidate 9 is not listed and is not counted in `pending_count`
- **AND** advice 69 is listed

#### Scenario: Advice added to todos is not pending

- **GIVEN** open advice 197 with `todo_ref` `58` delivered today and no other item
- **WHEN** the panel requests `GET /api/inbox`
- **THEN** advice 197 is listed with `todo_ref` `58` and `pending_count` is 0


<!-- @trace
source: advice-follows-todo
updated: 2026-12-05
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/todo/command/create_todo.go
  - cmd/rdbms/migrate/files/1796450000_update_advice_resolved_by.go
  - cmd/rdbms/migrate/version.go
  - database/models/inbox_advice.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_todo.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_repository.go
  - domain/todo/repository.go
  - domain/todo/todo.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/planning/overview.js
tests:
  - contract-tests/inbox_advice_thread_test.go
  - contract-tests/inbox_advice_todo_test.go
  - database/repository/advice_follows_todo_test.go
  - domain/inbox/advice_discussion_test.go
  - services/brain/advice_test.go
-->

---
### Requirement: Inbox action API

The settings API SHALL expose `POST /api/inbox/candidates/{id}/accept`, `/dismiss` and `/restore`, and `POST /api/inbox/advice/{id}/accept`, `/dismiss` and `/restore`. Candidate accept SHALL return `{ ok: true, ref }` on success, HTTP 409 while the same candidate is being added, HTTP 502 with `error` when the todo sink fails, leaving the candidate `pending`, and HTTP 504 after 120 seconds. Advice accept SHALL add the inbound source message with the highest message id owned by that advice through the same todo destination and content template as candidate accept, SHALL persist the returned ref as the advice `todo_ref`, SHALL NOT change the advice status, dismissal, or resolution, and SHALL return `{ ok: true, ref }` on success, HTTP 409 while that source message is being added, HTTP 502 with `error` when the todo sink fails, leaving `todo_ref` null, and HTTP 504 after 120 seconds. Advice accept SHALL return HTTP 400 when the advice is not sent, is dismissed or resolved, already has a `todo_ref`, or owns no inbound source message. Every action SHALL return HTTP 404 for an unknown id, HTTP 400 when the item is not in the state the action requires, and HTTP 503 when the inbox is not running.

#### Scenario: Sink failure

- **GIVEN** the todo sink fails with `notion 無回應`
- **WHEN** the panel accepts candidate 1
- **THEN** the response is HTTP 502 with `error` containing `notion 無回應`
- **AND** candidate 1 is still `pending`

#### Scenario: Accept while adding

- **GIVEN** candidate 1 is being added
- **WHEN** the panel accepts candidate 1 again
- **THEN** the response is HTTP 409

#### Scenario: Restore advice

- **GIVEN** advice 20 is dismissed
- **WHEN** the panel restores advice 20
- **THEN** `GET /api/inbox` lists advice 20

#### Scenario: Add advice to todos

- **GIVEN** sent advice 70 owns inbound source messages 16728 and 16741 in chat -1002809753968 topic 10
- **WHEN** the panel accepts advice 70 and the todo sink returns ref `#42`
- **THEN** the response is `{ ok: true, ref: "#42" }` and the todo was created from message 16741
- **AND** `GET /api/inbox` lists advice 70 with `todo_ref` `#42`

#### Scenario: Advice already added

- **GIVEN** advice 70 has `todo_ref` `#42`
- **WHEN** the panel accepts advice 70 again
- **THEN** the response is HTTP 400

#### Scenario: Advice sink failure keeps no ref

- **GIVEN** the todo sink fails with `notion 無回應`
- **WHEN** the panel accepts advice 70
- **THEN** the response is HTTP 502 with `error` containing `notion 無回應`
- **AND** advice 70 still has a null `todo_ref`

<!-- @trace
source: inbox-advice-candidate-dedupe
updated: 2026-11-18
code:
  - src/db/userdata.rs
  - src/settings/handlers.rs
  - src/db/store.rs
  - src/static/js/planning/todos.js
  - src/inbox/classifier.rs
  - src/inbox/digest.rs
  - src/brain.rs
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/planning/overview.js
  - src/static/js/inbox/detail.js
  - src/inbox/advice.rs
  - src/inbox/advice_store.rs
  - src/inbox/runtime.rs
  - src/static/js/planning/calendar.js
  - src/inbox/advice_agent.rs
  - src/db/schema.sql
  - scripts/test-control-panel.cjs
  - src/static/css/pages.css
  - src/inbox/pipeline.rs
  - src/inbox/candidates.rs
-->

---
### Requirement: Advice follows its todo

An advice SHALL follow all of its linked todos, re-evaluated in the same transaction as any todo status change, link or unlink: an open advice with at least one link whose linked todos are all `done` or `cancelled` SHALL get `resolved_at` and `resolved_by` `todo`; an advice with `resolved_by` `todo` that is not dismissed SHALL have `resolved_at` and `resolved_by` cleared when it has no link or any linked todo is `open` or `doing`. An advice resolved by re-evaluation or dismissed SHALL NOT change state through its todos. An advice SHALL be linked to a todo when the operator adds it to todos, when MCP `mytodo_add` creates a todo with that `advice_id`, and when MCP `mytodo_update` sets that `advice_id`, even when the advice already has other todos; a todo SHALL be linked to at most one advice. Advice whose todo was already closed before this behavior existed SHALL NOT be resolved retroactively. A resolved advice SHALL NOT be re-evaluated; later related messages in its source chat SHALL be handled as new inbound and MAY become a new advice.

#### Scenario: Todo done resolves the advice

- **GIVEN** open advice 197 linked only to todo 58
- **WHEN** todo 58 is marked `done`
- **THEN** advice 197 has `resolved_by` `todo` and is no longer listed by `GET /api/inbox`

#### Scenario: Reopening the todo reopens the advice

- **GIVEN** advice 197 was resolved by todo 58
- **WHEN** todo 58 goes back to `open`
- **THEN** advice 197 is open again and listed under its todo

#### Scenario: Todo created by the assistant links the advice

- **GIVEN** open advice 201 already linked to todo 59
- **WHEN** the assistant calls `mytodo_add` with `advice_id` 201 and the new todo is 60
- **THEN** advice 201 is linked to todos 59 and 60 and is resolved only when both are closed

#### Scenario: Re-evaluation resolution stays

- **GIVEN** advice 197 linked to todo 58 was resolved by re-evaluation
- **WHEN** todo 58 goes from `done` back to `open`
- **THEN** advice 197 stays resolved

#### Scenario: New message after resolution becomes a new advice

- **GIVEN** advice 197 was resolved by todo 58
- **WHEN** a new related message arrives in its source chat
- **THEN** advice 197 is not re-evaluated and the message is handled as new inbound


<!-- @trace
source: advice-multi-todo
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - application/inbox/query/list.go
  - application/todo/command/update_todo.go
  - application/todo/dto/dto.go
  - application/todo/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796700000_create_inbox_advice_todos.go
  - cmd/rdbms/migrate/version.go
  - controllers/inbox/controller.go
  - database/repository/heartbeat_source.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_todo.go
  - database/repository/todo.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_related.go
  - domain/todo/repository.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice.go
  - services/inbox/advice_buttons.go
  - services/inbox/advice_close.go
  - services/mcp/arguments.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/planning/overview.js
  - views/js/shared/advice-memo.js
  - views/mini/inbox.js
tests:
  - application/inbox/query/list_test.go
  - cmd/rdbms/migrate/advice_todos_test.go
  - controllers/inbox/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/advice_todo_helpers_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_accept_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/inbox/advice_related_test.go
  - services/events/tables_test.go
  - services/inbox/advice_buttons_test.go
  - services/inbox/advice_close_test.go
  - services/mcp/todo_tools_test.go
-->

---
### Requirement: Save an Advice memo to long-term memory

`POST /api/inbox/advice/{id}/memo` SHALL accept `title`, `content`, `tag`, `expires_at`, and optional `replace_id`, validated by the long-term memory rules. The Advice SHALL be sent and not dismissed or resolved (an Advice shown as expired in the inbox MAY still be saved); otherwise the API SHALL answer 400 with `這則建議已處理`. Without `replace_id` it SHALL insert a global memory with `source_advice_id` set to the Advice id and answer `{ok: true, memory_id}`; with `replace_id` it SHALL replace that memory's content, title, tag, and expiry and set its `source_advice_id` to the Advice id, answering 404 when the memory does not exist. When the Advice kind is `fyi` the same transaction SHALL dismiss the Advice and the answer SHALL carry `dismissed: true`; an `action` Advice SHALL keep its state. Validation errors and a full global scope SHALL answer 400 without writing anything and without dismissing. `GET /api/inbox` SHALL include for each Advice its `kind`, its `memo` (or null), and `memories`, the memories whose `source_advice_id` is that Advice, each with id and display title.

#### Scenario: Informational memo is saved and the Advice leaves the list

- **GIVEN** a sent open Advice 212 of kind `fyi`
- **WHEN** `POST /api/inbox/advice/212/memo` is sent with title `ProjectX v2.3 部署時間`, content, tag `ProjectX`, and expires_at `2026-12-12`
- **THEN** a global memory is inserted with `source_advice_id = 212`
- **AND** Advice 212 is dismissed and the answer carries `dismissed: true`

#### Scenario: Action memo keeps the Advice open

- **GIVEN** a sent open Advice 215 of kind `action`
- **WHEN** a memo is saved for it
- **THEN** a global memory is inserted with `source_advice_id = 215`
- **AND** Advice 215 stays open and `GET /api/inbox` lists that memory under its `memories`

#### Scenario: Memo replaces an existing memory

- **GIVEN** memory 17 exists
- **WHEN** a memo is saved for Advice 212 with `replace_id = 17`
- **THEN** memory 17 holds the new content, title, tag and expiry and `source_advice_id = 212`
- **AND** no new memory is inserted

#### Scenario: Invalid memo writes nothing

- **WHEN** a memo with a 61-character title is saved for an open `fyi` Advice
- **THEN** the API answers 400 with the title length error
- **AND** no memory is written and the Advice is not dismissed

#### Scenario: Handled Advice rejects a memo

- **WHEN** a memo is saved for a dismissed Advice
- **THEN** the API answers 400 with `這則建議已處理`


<!-- @trace
source: inbox-advice-memo
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - application/inbox/command/advice_thread.go
  - application/inbox/command/save_advice_memo.go
  - application/inbox/query/list.go
  - application/inbox/query/related.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_todo.go
  - database/repository/memory.go
  - docs/design/frontend.md
  - domain/inbox/advice_analysis.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_format.go
  - domain/inbox/advice_memo.go
  - domain/inbox/advice_proposal.go
  - domain/inbox/advice_reeval.go
  - domain/inbox/advice_related.go
  - domain/inbox/advice_repository.go
  - domain/memory/details.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/advice.go
  - services/inbox/advice_reeval.go
  - services/mcp/advice_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - views/css/pages.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/memo.js
tests:
  - application/inbox/query/list_test.go
  - contract-tests/inbox_advice_memo_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_memo_test.go
  - domain/inbox/advice_analysis_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_memo_test.go
  - domain/inbox/advice_related_test.go
  - services/brain/advice_test.go
  - services/inbox/advice_await_test.go
  - services/inbox/advice_memo_test.go
  - services/inbox/advice_test.go
  - services/mcp/advice_tools_test.go
  - services/mcp/short_lived_test.go
-->

---
### Requirement: Advice kind can be changed

`POST /api/inbox/advice/{id}/kind` with `{kind}` equal to `action`, `fyi` or `track` SHALL change the stored kind of an open Advice; switching to `track` SHALL fill tracking as described in inbox-tracking and set the next reminder, and switching away from `track` SHALL clear the next reminder; switching an Advice linked to a todo to `track` SHALL answer 400 with `這則已轉待辦，請在待辦裡處理`; for an Advice that is not open it SHALL answer 400 with `這則建議已處理`, and any other kind value SHALL answer 400. Linking an Advice of any kind to a todo (console or Telegram add to todos, or the assistant's `mytodo_add` with `advice_id`) SHALL set its kind to `action` in the same transaction as writing `todo_ref`. Saving a memo for an Advice whose kind is `action` SHALL NOT dismiss it.

#### Scenario: Adding an informational Advice to todos makes it an action

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** it is added to todos
- **THEN** its kind becomes `action` and its `todo_ref` is set
- **AND** a memo saved for it afterwards does not dismiss it

#### Scenario: Owner switches the kind manually

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "action"}`
- **THEN** Advice 212 has kind `action` and stays open without a todo

#### Scenario: Unknown kind is rejected

- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "todo"}`
- **THEN** the API answers 400 and the kind is unchanged

#### Scenario: Owner switches an action to tracking

- **GIVEN** an open Advice 212 of kind `action` whose newest owned inbound record is from `王小明`
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "track"}`
- **THEN** Advice 212 has kind `track` with waiting_on `王小明`, waiting_for equal to its title, no due date, and a next reminder 48 hours later

#### Scenario: Adding tracked Advice to todos ends tracking

- **GIVEN** an open Advice 212 of kind `track`
- **WHEN** it is added to todos
- **THEN** its kind becomes `action` and it has no next reminder

#### Scenario: Advice with a todo cannot be tracked

- **GIVEN** open Advice 212 is linked to a todo
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "track"}`
- **THEN** the API answers 400 with `這則已轉待辦，請在待辦裡處理` and the kind is unchanged


<!-- @trace
source: inbox-advice-tracking
updated: 2026-12-21
code:
  - application/inbox/command/advice.go
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_state.go
  - database/repository/inbox_advice_todo.go
  - database/repository/inbox_advice_tracking.go
  - docs/subsystems/inbox-advice.md
  - domain/inbox/advice_group.go
  - domain/inbox/advice_reeval.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_state.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_close.go
  - services/inbox/advice_reeval.go
  - services/inbox/advice_tracking.go
  - services/inbox/telegram.go
  - services/inbox/tracking_buttons.go
tests:
  - controllers/inbox/advice_tracking_send_test.go
  - controllers/inbox/advice_tracking_todo_test.go
  - controllers/inbox/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/advice_propose_fields_test.go
  - database/repository/inbox_advice_accept_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_advice_thread_test.go
  - database/repository/inbox_advice_tracking_test.go
  - database/repository/inbox_advice_tracking_todo_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_tracking_todo_test.go
  - services/events/publish_test.go
  - services/inbox/advice_await_test.go
  - services/inbox/advice_own_chat_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_tracking_atomic_test.go
  - services/inbox/advice_tracking_concurrent_test.go
  - services/inbox/advice_tracking_retry_test.go
  - services/inbox/advice_tracking_test.go
  - services/inbox/advice_tracking_todo_test.go
  - services/inbox/autoask_test.go
  - services/inbox/discussion_test.go
  - services/inbox/tracking_owner_test.go
-->

---
### Requirement: Related memories and Advice

`GET /api/inbox/advice/{id}/related` SHALL return up to 3 related memories and up to 3 related Advice. Related memories SHALL be chosen by the long-term memory similarity rule against the Advice memo (or, without a memo, its summary as title and its filled tag), over all memories with expired ones marked, each with id, display title, tag, expired, and reason (`同標籤`, `標題相近`, or both). Related Advice SHALL be other Advice still kept, scored +2 for the same source chat and topic, +1 for the same chat only, and +1 per distinct character bigram shared by the summaries, keeping scores of at least 2 ordered by score then id descending, each with id, summary, status (`待處理`, `已轉待辦`, or `已處理`), and reason (`同話題`, `同群組`, `內容相近`).

#### Scenario: Related lists the same-tag memory and the same-chat Advice

- **GIVEN** Advice 212 from `ProjectX 開發群` with memo tag `ProjectX`, memory 198 tagged `ProjectX`, and resolved Advice 188 from the same chat and topic
- **WHEN** `GET /api/inbox/advice/212/related` is called
- **THEN** memories include 198 with reason `同標籤`
- **AND** advice includes 188 with reason `同話題` and status `已處理`

#### Scenario: Unrelated items are not listed

- **GIVEN** a memory with another tag and no shared title bigram, and an Advice from another chat with no shared summary bigram
- **WHEN** related is requested
- **THEN** neither appears

<!-- @trace
source: inbox-advice-memo
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - application/inbox/command/advice_thread.go
  - application/inbox/command/save_advice_memo.go
  - application/inbox/query/list.go
  - application/inbox/query/related.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_todo.go
  - database/repository/memory.go
  - docs/design/frontend.md
  - domain/inbox/advice_analysis.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_format.go
  - domain/inbox/advice_memo.go
  - domain/inbox/advice_proposal.go
  - domain/inbox/advice_reeval.go
  - domain/inbox/advice_related.go
  - domain/inbox/advice_repository.go
  - domain/memory/details.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/advice.go
  - services/inbox/advice_reeval.go
  - services/mcp/advice_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - views/css/pages.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/memo.js
tests:
  - application/inbox/query/list_test.go
  - contract-tests/inbox_advice_memo_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_memo_test.go
  - domain/inbox/advice_analysis_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_memo_test.go
  - domain/inbox/advice_related_test.go
  - services/brain/advice_test.go
  - services/inbox/advice_await_test.go
  - services/inbox/advice_memo_test.go
  - services/inbox/advice_test.go
  - services/mcp/advice_tools_test.go
  - services/mcp/short_lived_test.go
-->

---
### Requirement: Advice dismissal carries a reason

`POST /api/inbox/advice/{id}/dismiss` (and the same route of the Mini App) SHALL accept an optional JSON body `{"reason": "handled" | "not_needed"}`. With a reason the advice SHALL be dismissed and the reason recorded with the dismissal. Without a body, without `reason`, or with `reason` null the advice SHALL be dismissed as before with no reason. Any other `reason` value, or a body that is not JSON, SHALL return HTTP 400 and change nothing. While an add of the inbound source message with the highest message id owned by the advice is in progress, the request SHALL return HTTP 409 and change nothing. The other responses of the action SHALL NOT change.

#### Scenario: Dismiss as handled

- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"handled"}`
- **THEN** advice 20 is dismissed and its dismissal records the reason `handled`

#### Scenario: Dismiss without a body

- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with no body
- **THEN** advice 20 is dismissed and its dismissal has no reason

#### Scenario: Unknown reason is refused

- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"later"}`
- **THEN** the response is HTTP 400 and advice 20 is still listed

#### Scenario: Dismiss while its source is being added

- **GIVEN** the source message of advice 20 is being added to the todos
- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"not_needed"}`
- **THEN** the response is HTTP 409 and advice 20 is still listed with no `dismiss` record

<!-- @trace
source: advice-dismiss-reason
updated: 2026-12-15
code:
  - wails-update-1373256744/telebrain-desktop-v0.31.0-windows-amd64.exe
-->