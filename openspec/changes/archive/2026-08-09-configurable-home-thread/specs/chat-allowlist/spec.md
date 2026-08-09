## ADDED Requirements

### Requirement: home_thread_id configuration validation

`ChatConfig` SHALL allow an optional `home_thread_id` field at the same level as `group_id`. When present and non-null, the value MUST be an integer topic id other than `1`. Config load MUST fail fast if `home_thread_id` is the integer `1`. Omitted or null `home_thread_id` SHALL be accepted and mean operator home thread `None`. This field does not replace per-chat `thread_ids` allowlisting.

#### Scenario: Reject literal 1 in home_thread_id

- **WHEN** config sets `chat.home_thread_id: 1`
- **THEN** config load fails with a validation error naming `home_thread_id`

#### Scenario: Accept null or omitted home_thread_id

- **WHEN** config omits `home_thread_id` or sets `home_thread_id: null`
- **THEN** config load succeeds and operator home thread is `None`

#### Scenario: Accept non-1 integer home_thread_id

- **WHEN** config sets `chat.home_thread_id: 42`
- **THEN** config load succeeds
