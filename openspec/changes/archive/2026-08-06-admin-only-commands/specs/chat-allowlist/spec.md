## ADDED Requirements

### Requirement: config.chat.admin_id is required and must be a member of some chat's user_ids

`ChatConfig` SHALL require an `admin_id: int` field, global across all chats in `config.chat.allowed`. Configuration loading SHALL fail with a validation error when `admin_id` is missing, and SHALL also fail when `admin_id` does not appear in the `user_ids` of at least one entry in `config.chat.allowed`.

#### Scenario: Missing admin_id fails config load

- **WHEN** `config.yaml`'s `chat` section omits `admin_id`
- **THEN** configuration loading fails with a validation error

#### Scenario: admin_id not present in any chat's user_ids fails config load

- **WHEN** `config.yaml` sets `chat.admin_id` to a value that does not appear in any `chat.allowed.<chat_id>.user_ids` list
- **THEN** configuration loading fails with a validation error

#### Scenario: admin_id present in at least one chat's user_ids loads successfully

- **WHEN** `config.yaml` sets `chat.admin_id` to a value that appears in `chat.allowed.<chat_id>.user_ids` for at least one `chat_id`
- **THEN** configuration loading succeeds

### Requirement: Only the configured admin can trigger slash commands

For an inbound message that already passed the existing chat/user/thread allowlist and that looks like a slash command (`commands.looks_like_command()` is true), the system SHALL further require that the message's sender id equals `config.chat.admin_id`. When the sender is not the admin, the system SHALL discard the message silently from the user's perspective — it SHALL NOT be parsed as a command, SHALL NOT produce a reply, and SHALL NOT be forwarded to the brain as an ordinary conversation message — and SHALL emit a warning log. This check applies to every slash command uniformly; there is no per-command exception. Messages that do not look like a slash command are unaffected by this requirement and continue to be governed solely by the existing chat/user/thread allowlist.

#### Scenario: The admin can use slash commands

- **WHEN** the user whose id equals `config.chat.admin_id` sends `/task 到 crm-tool 專案中，執行 crm 更新流程` in an allowed chat
- **THEN** the message is parsed and dispatched as a command as before this requirement

#### Scenario: A non-admin allowed user cannot use slash commands

- **WHEN** a user who is in `chat.allowed.<chat_id>.user_ids` but whose id does not equal `config.chat.admin_id` sends `/task <description>` in an allowed chat
- **THEN** the message is not parsed as a command
- **AND** no reply is sent
- **AND** a warning is logged

#### Scenario: A non-admin's command text is not forwarded to the brain

- **WHEN** a non-admin allowed user sends a message starting with `/`
- **THEN** the message is not forwarded to `Brain.handle()` or any other ordinary-conversation path

#### Scenario: Non-admin ordinary conversation is unaffected

- **WHEN** a non-admin allowed user sends a message that does not start with `/`
- **THEN** the message is processed exactly as it was before this requirement, governed only by the existing chat/user/thread allowlist
