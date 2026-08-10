## ADDED Requirements

### Requirement: Operator home thread cannot be closed via /close

The system SHALL reject `/close` when the command targets the operator home key for `chat.group_id` (the configured `home_thread_id` string, or `thread_id = None` General when home is unset). Rejection SHALL leave the Telegram topic (or General) and any `sessions` row unchanged.

#### Scenario: Configured home rejects /close

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** admin sends `/close` in topic `42` of `G`
- **THEN** the system returns an error
- **AND** does not call `close_thread` for that topic

#### Scenario: Unset home General rejects /close

- **GIVEN** `home_thread_id` is omitted
- **WHEN** admin sends `/close` in `group_id` with `thread_id = None`
- **THEN** the system returns an error or usage string
- **AND** does not call `close_thread`
