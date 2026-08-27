## ADDED Requirements

### Requirement: chat_allowed rows carry an optional display label

The `chat_allowed` table SHALL allow an optional `label` column (nullable TEXT) that identifies a chat by a human-readable name for display purposes only. The `label` value SHALL NOT participate in inbound allowlist matching (chat id, user id, or thread id lookups). Loading settings SHALL read this column and expose it on `ChatAccess`, and the value SHALL round-trip through save without alteration. An absent or empty label SHALL be treated as no label (`NULL`) and SHALL NOT cause a validation failure.

#### Scenario: Label round-trips through save and load

- **WHEN** a `chat_allowed` entry is saved with label `工程群`
- **THEN** loading settings from the store returns that chat's `ChatAccess.label` equal to `工程群`

#### Scenario: Missing label does not fail validation

- **WHEN** a `chat_allowed` row is saved with no label
- **THEN** settings load succeeds and that chat's `ChatAccess.label` is `None`

##### Example: label is independent of allowlist matching

- **GIVEN** `allowed[-100].label = "工程群"` and `allowed[-100].user_ids = [1]`
- **WHEN** a message arrives from user `1` in chat `-100`
- **THEN** the allowlist match succeeds exactly as it would with no label set
