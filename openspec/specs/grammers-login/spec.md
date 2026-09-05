# grammers-login Specification

## Purpose

TBD - created by archiving change 'grammers-user-client-login'. Update Purpose after archive.

## Requirements

### Requirement: Production login uses grammers MTProto

The production settings login path SHALL authenticate the operator Telegram user account through a grammers-based MTProto client. Completing phone code submission, and cloud password when Telegram requires it, SHALL leave a locally reopenable session that the settings status API reports as connected. The system SHALL NOT use the unimplemented stub backend as the default login factory in production builds.

#### Scenario: Default factory is not the unimplemented stub

- **WHEN** the application constructs the default user-client login backend factory
- **THEN** the backend is capable of initiating a real Telegram login code request (grammers-backed)
- **THEN** it is not the unimplemented stub that only returns a fixed "not wired" error

#### Scenario: Successful grammers login marks connected

- **WHEN** the operator completes api_id, api_hash, phone, login code, and optional 2FA via settings APIs against a grammers backend
- **THEN** a local session store exists for that user client
- **THEN** `GET /settings/api/user-client/status` reports `connected` true
- **THEN** the JSON body does not include raw session secret bytes

#### Scenario: Invalid login code surfaces a clear error

- **WHEN** the operator submits an invalid login code
- **THEN** the settings API returns a readable failure
- **THEN** the client is not marked connected
- **THEN** no successful session authorization is recorded for that attempt

#### Scenario: Unregistered phone is rejected without signup

- **WHEN** Telegram indicates the phone number requires signup rather than sign-in
- **THEN** the settings API returns a readable error stating the account must be registered in an official Telegram app first
- **THEN** the client is not marked connected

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