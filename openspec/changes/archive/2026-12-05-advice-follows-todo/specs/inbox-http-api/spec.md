## ADDED Requirements

### Requirement: Advice follows its todo

When a todo becomes `done` or `cancelled`, every open advice whose `todo_ref` is that todo id SHALL get `resolved_at` and `resolved_by` `todo` in the same transaction as the todo change. When that todo goes from `done` or `cancelled` back to `open` or `doing`, every advice with that `todo_ref` and `resolved_by` `todo` that is not dismissed SHALL have `resolved_at` and `resolved_by` cleared. An advice resolved by re-evaluation SHALL NOT be reopened by its todo. An advice SHALL be linked to a todo when the operator adds it to todos, and when MCP `mytodo_add` creates a todo with that `advice_id` while the advice is open and has no `todo_ref`; an existing `todo_ref` SHALL NOT be overwritten. Advice whose todo was already closed before this behavior existed SHALL NOT be resolved retroactively. When an advice is linked to a todo that is already `done` or `cancelled`, the advice SHALL be resolved by the todo at link time. A resolved advice SHALL NOT be re-evaluated; later related messages in its source chat SHALL be handled as new inbound and MAY become a new advice.

#### Scenario: Todo done resolves the advice

- **GIVEN** open advice 197 with `todo_ref` `58`
- **WHEN** todo 58 is marked `done`
- **THEN** advice 197 has `resolved_by` `todo` and is no longer listed by `GET /api/inbox`

#### Scenario: Reopening the todo reopens the advice

- **GIVEN** advice 197 was resolved by todo 58
- **WHEN** todo 58 goes back to `open`
- **THEN** advice 197 is open again and listed under its todo

#### Scenario: Todo created by the assistant links the advice

- **GIVEN** open advice 201 without `todo_ref`
- **WHEN** the assistant calls `mytodo_add` with `advice_id` 201 and the new todo is 60
- **THEN** advice 201 has `todo_ref` `60` and is resolved when todo 60 is marked `done`

#### Scenario: Re-evaluation resolution stays

- **GIVEN** advice 197 with `todo_ref` `58` was resolved by re-evaluation
- **WHEN** todo 58 goes from `done` back to `open`
- **THEN** advice 197 stays resolved

#### Scenario: New message after resolution becomes a new advice

- **GIVEN** advice 197 was resolved by todo 58
- **WHEN** a new related message arrives in its source chat
- **THEN** advice 197 is not re-evaluated and the message is handled as new inbound

## MODIFIED Requirements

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


