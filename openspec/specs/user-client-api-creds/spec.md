# user-client-api-creds Specification

## Purpose

TBD - created by archiving change 'persist-user-client-api-creds'. Update Purpose after archive.

## Requirements

### Requirement: User-client API credentials persist across restarts

After a successful user-client login, the system SHALL persist the Telegram application `api_id` and `api_hash` used for that login in SQLite-backed settings. On a later process start, those values SHALL be available so a grammers client can be reopened with the existing session without requiring the operator to re-enter the credentials. The `api_hash` SHALL be treated as a secret in settings API responses (masked with the same keep-mask convention as other tokens). The user-client status endpoint SHALL NOT return the raw `api_hash`. Session auth material SHALL remain in the dedicated session store, not substituted by these columns.

#### Scenario: Successful login stores api_id and api_hash

- **WHEN** the operator completes user-client login with a given api_id and api_hash
- **THEN** a subsequent settings load includes that api_id
- **THEN** the stored api_hash is available server-side for reopen or a later login
- **THEN** the settings API response to the UI masks the api_hash rather than echoing the plaintext

#### Scenario: Restart reopen does not require retyping credentials

- **WHEN** api_id and api_hash were persisted from a prior successful login
- **AND** a valid grammers-reopenable session file exists
- **THEN** the runtime can read api_id (and api_hash if needed for re-auth flows) from settings without a new settings-page credential entry in that restart path

#### Scenario: Incomplete login does not persist credentials

- **WHEN** the operator requests a login code but does not complete authorization
- **THEN** settings do not gain a new successful-login credential pair solely from that incomplete attempt

<!-- @trace
source: persist-user-client-api-creds
updated: 2026-09-05
code:
  - src/main.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/db/settings.rs
  - AGENTS.md
  - inbox/last_digest_end.utc
  - src/config.rs
  - src/settings/handlers.rs
  - src/settings/state.rs
  - src/db/schema.sql
  - src/db/store.rs
-->