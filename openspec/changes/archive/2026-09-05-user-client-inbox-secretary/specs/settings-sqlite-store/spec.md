## ADDED Requirements

### Requirement: SQLite stores inbox secretary and user-client settings

The application SQLite database SHALL persist inbox secretary settings required at runtime, including digest clock times, raw and summary retention days, processed-retention window when distinct, DM whitelist chat ids, and group whitelist chat ids. Opening or migrating a store SHALL ensure the schema for these settings exists. Load and save of runtime settings SHALL round-trip these fields. Absence of a user-client session path or presence flag SHALL be representable such that inbox features stay disabled until login succeeds.

#### Scenario: Schema present after connect

- **WHEN** the application opens a database
- **THEN** the schema required for inbox digest times, retention settings, and DM/group whitelists exists

#### Scenario: Round-trip digest times and whitelists

- **WHEN** settings are saved with digest times `09:00` and `21:00`, DM whitelist `[111]`, and group whitelist `[-100222]`
- **AND** settings are loaded again
- **THEN** the loaded config contains those digest times and whitelist ids

#### Scenario: Default digest times when unset

- **WHEN** a fresh database has never stored inbox digest times
- **THEN** load surfaces default digest times `12:30` and `20:00`

### Requirement: User-client session material is not stored inside app_settings plaintext columns casually

Session secrets for the user client SHALL be stored on the local machine in a dedicated session file or equivalent secret store referenced by settings, not pasted into ordinary operator-visible config text fields. Settings load/save SHALL persist enough state to know whether a session is configured without returning the raw secret to the settings UI API.

#### Scenario: Save records session configured without UI secret echo

- **WHEN** user-client login succeeds and settings are saved
- **THEN** subsequent settings API reads used by the UI indicate the client is configured or connected
- **THEN** those reads do not include the raw session payload

