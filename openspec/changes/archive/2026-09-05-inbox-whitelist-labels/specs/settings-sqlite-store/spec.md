## MODIFIED Requirements

### Requirement: SQLite stores inbox secretary and user-client settings

The application SQLite database SHALL persist inbox secretary settings required at runtime, including digest clock times, raw and summary retention days, processed-retention window when distinct, DM and group whitelist entries (each with chat id and optional display label), and after successful user-client login the Telegram application `api_id` and `api_hash` used for that client. Opening or migrating a store SHALL ensure the schema for these settings exists, including a nullable label column on inbox whitelist storage. Load and save of runtime settings SHALL round-trip these fields. Absence of a user-client session path or presence flag SHALL be representable such that inbox features stay disabled until login succeeds. The `api_hash` column is a settings secret subject to mask-on-read; session auth blobs remain outside ordinary plaintext UI fields.

#### Scenario: Schema present after connect

- **WHEN** the application opens a database
- **THEN** the schema required for inbox digest times, retention settings, DM/group whitelists with optional labels, and user-client api_id/api_hash exists

#### Scenario: Round-trip digest times and whitelists

- **WHEN** settings are saved with digest times `09:00` and `21:00`, DM whitelist entry chat id `111` with label `小美`, and group whitelist entry chat id `-100222` with no label
- **AND** settings are loaded again
- **THEN** the loaded config contains those digest times, whitelist ids, and the DM label `小美`

#### Scenario: Default digest times when unset

- **WHEN** a fresh database has never stored inbox digest times
- **THEN** load surfaces default digest times `12:30` and `20:00`

#### Scenario: Round-trip user-client api credentials

- **WHEN** settings are saved with user-client api_id `12345` and api_hash `secret-hash`
- **AND** settings are loaded again
- **THEN** the loaded config contains api_id `12345` and api_hash `secret-hash`

#### Scenario: Legacy whitelist rows gain nullable label

- **WHEN** an older database has inbox whitelist rows without a label column
- **AND** the store is opened
- **THEN** schema ensure adds a nullable label column without dropping existing chat ids
