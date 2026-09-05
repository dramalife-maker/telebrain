## ADDED Requirements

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
