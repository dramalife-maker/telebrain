# telegram-user-client Specification

## Purpose

TBD - created by archiving change 'user-client-inbox-secretary'. Update Purpose after archive.

## Requirements

### Requirement: User client is optional and gates the inbox secretary

The system SHALL treat Telegram user-client authentication as optional. When no valid user-client session is available, the system SHALL leave inbox capture and inbox digest disabled and SHALL continue operating the existing bot and brain paths unchanged. When a valid session exists, the system SHALL enable inbox capture and digest according to inbox settings.

#### Scenario: No session keeps inbox off

- **WHEN** the application starts without a valid user-client session
- **THEN** inbox capture does not write JSONL files
- **THEN** the digest job performs no candidate analysis
- **THEN** the bot and brain continue to accept ordinary bot traffic

#### Scenario: Valid session enables inbox

- **WHEN** a valid user-client session is present
- **AND** inbox whitelist settings exist
- **THEN** inbox capture and digest run according to those settings


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Desktop settings can complete user-client login

The settings UI SHALL provide a flow to supply Telegram API credentials (`api_id`, `api_hash`), request a login code for the operator phone number, submit the code, and when required submit a 2FA password. On success the system SHALL persist a grammers-reopenable session on the local machine, separate from the bot token, and SHALL surface a connected status in the settings UI without echoing raw session secrets back to the page. The default production login backend SHALL be the grammers implementation; tests MAY inject a mock backend.

#### Scenario: Successful login persists session

- **WHEN** the operator completes the settings login flow with valid credentials and code
- **THEN** a user-client session file or equivalent secret is stored locally in a grammers-reopenable form
- **THEN** the settings UI shows the client as connected
- **THEN** the settings API response does not include the raw session payload

#### Scenario: 2FA required

- **WHEN** Telegram requires a cloud password after the login code
- **THEN** the settings UI accepts the password as the next step
- **THEN** a successful password submission completes login as above


<!-- @trace
source: grammers-user-client-login
updated: 2026-09-05
code:
  - src/telegram_user/auth.rs
  - src/inbox/digest.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/mcp/tools.rs
  - src/settings/state.rs
  - Cargo.toml
  - src/config.rs
  - src/inbox/candidates.rs
  - src/inbox/confirm.rs
  - src/inbox/names.rs
  - src/db/schema.sql
  - src/inbox/gate.rs
  - src/inbox/runtime.rs
  - src/inbox/mod.rs
  - src/inbox/schedule.rs
  - src/inbox/whitelist.rs
  - src/telegram_user/supervision.rs
  - src/db/settings.rs
  - src/inbox/mention.rs
  - src/inbox/record.rs
  - src/settings/mod.rs
  - src/inbox/capture.rs
  - src/settings/tests.rs
  - src/db/store.rs
  - src/telegram_user/grammers_login.rs
  - src/lib.rs
  - src/main.rs
  - src/telegram_user/session_store.rs
  - src/telegram_user/mod.rs
  - src/inbox/store.rs
  - src/inbox/summary.rs
-->

---
### Requirement: Session failure disables inbox after retries and alerts

When an established user-client session fails to connect or authorize, the system SHALL retry within a bounded budget. If retries are exhausted, the system SHALL disable inbox capture and digest, SHALL send one alert through the bot to the operator home chat or home thread, and SHALL mark the settings UI as requiring re-login.

#### Scenario: Transient failure recovers without alert

- **WHEN** a user-client connection fails once and a later retry within budget succeeds
- **THEN** inbox remains enabled
- **THEN** the system does not send a session-failure alert

#### Scenario: Exhausted retries disable and alert

- **WHEN** user-client connection or auth failures exceed the retry budget
- **THEN** inbox capture and digest stop
- **THEN** the bot delivers a session-failure alert to the operator home destination
- **THEN** the settings UI indicates re-login is required

<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: User-client session file is grammers-reopenable

A successfully completed production login SHALL persist session material in a form that a grammers client can reopen on a later process start without repeating the phone-code flow. The inbox and settings "valid session" checks SHALL treat that persisted store as the session presence signal (together with the configured flag where already required). Legacy mock-only session blobs that are not grammers-reopenable SHALL NOT count as a valid production session.

#### Scenario: Reopen after restart without new code

- **WHEN** a production login has completed and written the local session store
- **AND** the process restarts with the same data directory
- **THEN** a grammers client can open that session store without requesting a new login code solely due to missing local session material

#### Scenario: Mock blob is not a valid production session

- **WHEN** the data directory contains only a non-grammers mock session blob
- **THEN** production connected / inbox-active checks do not treat it as a valid user-client session

<!-- @trace
source: grammers-user-client-login
updated: 2026-09-05
code:
  - src/telegram_user/auth.rs
  - src/inbox/digest.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/mcp/tools.rs
  - src/settings/state.rs
  - Cargo.toml
  - src/config.rs
  - src/inbox/candidates.rs
  - src/inbox/confirm.rs
  - src/inbox/names.rs
  - src/db/schema.sql
  - src/inbox/gate.rs
  - src/inbox/runtime.rs
  - src/inbox/mod.rs
  - src/inbox/schedule.rs
  - src/inbox/whitelist.rs
  - src/telegram_user/supervision.rs
  - src/db/settings.rs
  - src/inbox/mention.rs
  - src/inbox/record.rs
  - src/settings/mod.rs
  - src/inbox/capture.rs
  - src/settings/tests.rs
  - src/db/store.rs
  - src/telegram_user/grammers_login.rs
  - src/lib.rs
  - src/main.rs
  - src/telegram_user/session_store.rs
  - src/telegram_user/mod.rs
  - src/inbox/store.rs
  - src/inbox/summary.rs
-->

---
### Requirement: Login success persists API credentials for reopen

When desktop settings login completes successfully, the system SHALL persist the `api_id` and `api_hash` used in that flow into SQLite-backed inbox/user-client settings so a later restart can reopen or re-authenticate without requiring the operator to type those values again. Status responses SHALL continue to omit raw session secrets and SHALL omit raw `api_hash`.

#### Scenario: Authorized login writes credentials

- **WHEN** user-client login reaches the authorized step
- **THEN** settings retain the api_id used for that login
- **THEN** settings retain the api_hash server-side for later use
- **THEN** status JSON does not include the raw api_hash or session payload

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

---
### Requirement: Session failure stops the receive loop after retries

When the long-lived user-client receive loop encounters repeated session or connection failures beyond the configured retry budget, the system SHALL stop receive, disable inbox according to existing session-failure policy, and alert on the bot home destination. Transient failures that recover within budget SHALL NOT disable inbox and SHALL NOT alert.

#### Scenario: Transient failure recovers without alert

- **WHEN** the receive loop hits a transient connection error
- **AND** the next attempt succeeds within the retry budget
- **THEN** inbox remains enabled
- **THEN** no session-failure alert is sent

#### Scenario: Exhausted retries disable and alert

- **WHEN** receive failures exceed the retry budget
- **THEN** inbox receive stops
- **THEN** the operator is alerted on the bot home destination
- **THEN** settings treat the client as needing re-login

<!-- @trace
source: grammers-inbox-receive
updated: 2026-09-05
code:
  - src/inbox/gate.rs
  - src/telegram_user/session_store.rs
  - src/inbox/capture.rs
  - src/db/schema.sql
  - src/settings/page.html
  - src/db/settings.rs
  - src/inbox/digest.rs
  - src/inbox/mod.rs
  - src/settings/tests.rs
  - src/telegram_user/grammers_login.rs
  - src/telegram_user/mod.rs
  - src/inbox/schedule.rs
  - Cargo.toml
  - src/brain.rs
  - src/inbox/candidates.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/db/store.rs
  - src/inbox/confirm.rs
  - src/telegram_user/supervision.rs
  - src/config.rs
  - src/settings/state.rs
  - src/inbox/record.rs
  - src/inbox/names.rs
  - src/inbox/runtime.rs
  - src/settings/handlers.rs
  - src/telegram_user/receive.rs
  - src/inbox/summary.rs
  - src/inbox/whitelist.rs
  - src/main.rs
  - src/inbox/mention.rs
  - src/lib.rs
  - src/telegram_user/auth.rs
  - AGENTS.md
  - src/settings/mod.rs
-->