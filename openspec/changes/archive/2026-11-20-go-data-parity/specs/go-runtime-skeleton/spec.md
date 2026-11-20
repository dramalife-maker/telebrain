## ADDED Requirements

### Requirement: Data migrations and seed parity

On every startup and in the `cmd/rdbms` migration command, the Go implementation SHALL apply the same data migrations and seed data as the Rust implementation's database open sequence: it SHALL insert the default `agent_models` rows that the Rust implementation seeds without overwriting existing rows; it SHALL move rows from legacy `inbox_dm_whitelist` and `inbox_group_whitelist` tables into `inbox_whitelist` with kinds `dm` and `group` and then drop the legacy tables; and it SHALL rebuild a `todos` table whose status CHECK constraint does not allow `doing` so that it allows `open`, `doing`, `done` and `cancelled`, preserving every row, in one transaction, skipping the rebuild when `doing` is already allowed. Running these steps repeatedly SHALL leave the data unchanged.

#### Scenario: Default models are seeded once

- **WHEN** the Go executable starts twice on an empty database
- **THEN** `agent_models` contains the same rows as a database created by the Rust executable, without duplicates

#### Scenario: Legacy whitelist is migrated

- **GIVEN** a database with legacy `inbox_dm_whitelist` row 111 and `inbox_group_whitelist` row -100
- **WHEN** the Go executable starts
- **THEN** `inbox_whitelist` contains 111 as `dm` and -100 as `group` and the legacy tables no longer exist

#### Scenario: Old todos constraint is relaxed

- **GIVEN** a database whose `todos` CHECK constraint allows only `open`, `done` and `cancelled` and that holds two todos
- **WHEN** the Go executable starts
- **THEN** a todo can be written with status `doing` and both existing todos are unchanged

### Requirement: Settings save validation parity

`PUT /settings/api/config` in the Go implementation SHALL validate the submitted configuration with the same rules as the Rust implementation's save validation and SHALL respond with the same HTTP status and the same list of field errors when validation fails, without saving.

#### Scenario: Missing required field

- **WHEN** the console submits a configuration without the bot token
- **THEN** the Go executable responds with the same status and field error as the Rust executable and nothing is saved
