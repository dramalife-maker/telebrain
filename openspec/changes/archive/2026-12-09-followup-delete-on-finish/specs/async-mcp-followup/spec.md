## MODIFIED Requirements

### Requirement: Brain can create cancel and list followups via MCP

The telebrain MCP server SHALL expose `followup_add`, `followup_list`, and `followup_cancel`. `followup_add` SHALL require non-empty `title`, `prompt`, `chat_id`, and a catalog-valid `agent_type`; it SHALL accept optional `message_thread_id`, `interval_seconds` (default 300, minimum 60), and `agent_model`, and SHALL NOT accept a project. On success it SHALL set `next_run` to approximately now plus `interval_seconds` and `attempt_count` to 0. `followup_list` SHALL return followup rows only. `followup_cancel` SHALL delete an `active` followup so it is no longer due and no longer listed; unknown ids SHALL return an error string without affecting other rows. These tool names SHALL be included in the brain tool allowlist and permission-title generation.

#### Scenario: followup_add schedules the first check about five minutes out

- **WHEN** `followup_add` succeeds with default `interval_seconds`
- **THEN** the new row has `interval_seconds=300`
- **AND** `next_run` is within a small clock skew of now+300 seconds

##### Example: default interval

| Field | Value |
| ----- | ----- |
| interval_seconds omitted | 300 |
| next_run | now + 300s (± few seconds) |

#### Scenario: followup_add rejects unknown agent_type

- **WHEN** `followup_add` is called with an `agent_type` absent from the agent catalog
- **THEN** the tool returns an error string
- **AND** no followup row is inserted

#### Scenario: followup_cancel stops further runs

- **WHEN** an `active` followup id `N` exists
- **AND** a caller invokes `followup_cancel` for `N`
- **THEN** followup `N` is deleted, no longer selected as due by the followup runner and no longer listed

### Requirement: Completing a followup notifies the resident brain with the final result only

The telebrain MCP server SHALL expose `followup_complete` that accepts a followup id and a non-empty `result_summary`. When invoked for an `active` followup, the system SHALL mark that followup `done`, SHALL ensure the bound chat/thread receives a final user-visible result (using the agent's already-relayed reply if present, otherwise sending `result_summary`), and SHALL deliver exactly one followup-result silent prompt containing `result_summary` to the resident brain session for that exact `(chat_id, message_thread_id)`, including non-main-chat task topics. If that brain session is live and not holding an in-flight `prompt()` lock, the silent prompt SHALL be delivered immediately and the followup then deleted. If the session is busy or not currently live, the system SHALL persist the pending summary and SHALL deliver the silent prompt once when the session is next able to accept it, then delete the followup. A followup SHALL be deleted only after its silent prompt was delivered to that session; when delivery fails the followup SHALL stay with its pending summary and be retried at that session's next turn. The system SHALL NOT write followup results into the `memories` table as part of this path. Calls for unknown or non-`active` ids SHALL return an error string and SHALL NOT change other rows.

#### Scenario: Complete while brain is idle injects immediately

- **WHEN** `followup_complete` succeeds for a followup bound to chat `C` thread `T`
- **AND** the resident brain session for `(C, T)` is live and not in an in-flight `prompt()`
- **THEN** that session receives one silent prompt containing the `result_summary`
- **AND** the followup is deleted

#### Scenario: Complete while brain is busy queues then drains

- **WHEN** `followup_complete` succeeds for `(C, T)`
- **AND** that session currently has an in-flight `prompt()`
- **THEN** the followup is stored as `done` with brain notification still pending
- **AND** after that in-flight prompt finishes, the session receives one silent prompt containing the `result_summary` and the followup is deleted

#### Scenario: Task topic receives the final silent notify

- **WHEN** `followup_complete` succeeds for a followup bound to a non-main-chat task topic
- **AND** that topic's resident session is live and idle
- **THEN** that topic session receives the followup-result silent prompt

#### Scenario: followup_complete does not create a memory row

- **WHEN** `followup_complete` succeeds with any `result_summary`
- **THEN** no new row is inserted into `memories` solely because of that completion

#### Scenario: Failed delivery keeps the followup

- **GIVEN** followup `N` is done with a pending summary for `(C, T)`
- **WHEN** the silent prompt to that session fails
- **THEN** followup `N` is kept with its pending summary
- **AND** it is delivered and deleted at that session's next successful turn

## ADDED Requirements

### Requirement: Abandoned followups are deleted and old finished rows are cleaned once

When a followup uses its last attempt it SHALL be deleted instead of being kept as `abandoned`. A one-time migration SHALL delete every `abandoned` followup and every `done` followup except those with `brain_notified = 0` and a non-null `result_summary`, in one statement without batching; it SHALL be idempotent and rely on the automatic pre-migration backup for rollback.

#### Scenario: Cleanup keeps undelivered results

- **GIVEN** followups: active #5; done #1 with an undelivered result; done #2 without a result; done #3 already delivered; abandoned #4
- **WHEN** the migration runs twice
- **THEN** #5 and #1 remain, #2, #3 and #4 are deleted, and the second run changes nothing