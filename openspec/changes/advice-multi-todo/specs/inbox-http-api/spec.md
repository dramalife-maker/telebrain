## MODIFIED Requirements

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