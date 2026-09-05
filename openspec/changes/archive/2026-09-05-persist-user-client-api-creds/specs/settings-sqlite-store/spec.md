## MODIFIED Requirements

### Requirement: SQLite stores inbox secretary and user-client settings

The application SQLite database SHALL persist inbox secretary settings required at runtime, including digest clock times, raw and summary retention days, processed-retention window when distinct, DM whitelist chat ids, group whitelist chat ids, and after successful user-client login the Telegram application `api_id` and `api_hash` used for that client. Opening or migrating a store SHALL ensure the schema for these settings exists. Load and save of runtime settings SHALL round-trip these fields. Absence of a user-client session path or presence flag SHALL be representable such that inbox features stay disabled until login succeeds. The `api_hash` column is a settings secret subject to mask-on-read; session auth blobs remain outside ordinary plaintext UI fields.

#### Scenario: Schema present after connect

- **WHEN** the application opens a database
- **THEN** the schema required for inbox digest times, retention settings, DM/group whitelists, and user-client api_id/api_hash exists

#### Scenario: Round-trip digest times and whitelists

- **WHEN** settings are saved with digest times `09:00` and `21:00`, DM whitelist `[111]`, and group whitelist `[-100222]`
- **AND** settings are loaded again
- **THEN** the loaded config contains those digest times and whitelist ids

#### Scenario: Default digest times when unset

- **WHEN** a fresh database has never stored inbox digest times
- **THEN** load surfaces default digest times `12:30` and `20:00`

#### Scenario: Round-trip user-client api credentials

- **WHEN** settings are saved with user-client api_id `12345` and api_hash `secret-hash`
- **AND** settings are loaded again
- **THEN** the loaded config contains api_id `12345` and api_hash `secret-hash`
