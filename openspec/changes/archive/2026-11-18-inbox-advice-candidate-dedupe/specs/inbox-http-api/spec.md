## MODIFIED Requirements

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
