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

`inbox_advice_batches` SHALL record `sent_at` when an advice is delivered, `dismissed_at` when the operator dismisses it, and `resolved_at` when re-evaluation marks it resolved. Existing `sent` rows SHALL get `sent_at` from `updated_at` once. Dismissing and restoring SHALL apply only to `sent` advice without `resolved_at`; restoring SHALL clear `dismissed_at`. Re-evaluation updates SHALL NOT change `sent_at`.

#### Scenario: Backfill

- **GIVEN** a `sent` advice without `sent_at` updated at `2026-11-10 12:00:00`
- **WHEN** the database is migrated
- **THEN** its `sent_at` is `2026-11-10 12:00:00`

#### Scenario: Resolved advice cannot be dismissed

- **GIVEN** advice 20 has `resolved_at` set
- **WHEN** the panel dismisses advice 20
- **THEN** the response is HTTP 400

---
### Requirement: Inbox listing API

`GET /api/inbox` SHALL return `last_digest_at`, `next_digest_at`, `pending_count`, the `pending` candidates and the `sent` advice without `dismissed_at` and without `resolved_at`, each newest first, with times in UTC. Each candidate SHALL include its id, chat id, topic id, message id, label, chat title, topic title, message date, text and creation time; each advice SHALL include its id, chat title, topic title, summary, facts, next step, questions, reply draft, `sent_at`, and `todo_ref`, where the advice fields reflect the latest re-evaluation update and `todo_ref` is null until the advice has been added to todos. A pending candidate whose `(chat_id, thread_key, message_id)` is owned by an Advice batch in `ready` or `sent` status SHALL NOT be listed and SHALL NOT be counted. An item SHALL be `expired` when the candidate was created, or the advice delivered, more than 7 days ago. `pending_count` SHALL count only listed items that are not expired. `next_digest_at` SHALL be the next of `inbox.digest_times` in `scheduler.timezone`, or null when none is set. When the inbox is not running the response SHALL be `{ ok: true, enabled: false }`.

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