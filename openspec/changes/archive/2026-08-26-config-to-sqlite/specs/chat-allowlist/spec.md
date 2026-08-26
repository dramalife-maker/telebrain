## MODIFIED Requirements

### Requirement: config.chat.admin_id is required and must be a member of some chat's user_ids

`ChatConfig` SHALL require an `admin_id: int` field, global across all chats in `config.chat.allowed`. Configuration loading from the settings store SHALL fail with a validation error when `admin_id` is missing, and SHALL also fail when `admin_id` does not appear in the `user_ids` of at least one entry in `config.chat.allowed`.

#### Scenario: Missing admin_id fails config load

- **WHEN** persisted chat settings omit `admin_id`
- **THEN** configuration loading fails with a validation error

#### Scenario: admin_id not present in any chat's user_ids fails config load

- **WHEN** persisted settings set `chat.admin_id` to a value that does not appear in any `chat.allowed.<chat_id>.user_ids` list
- **THEN** configuration loading fails with a validation error

#### Scenario: admin_id present in at least one chat's user_ids loads successfully

- **WHEN** persisted settings set `chat.admin_id` to a value that appears in `chat.allowed.<chat_id>.user_ids` for at least one `chat_id`
- **THEN** configuration loading succeeds
