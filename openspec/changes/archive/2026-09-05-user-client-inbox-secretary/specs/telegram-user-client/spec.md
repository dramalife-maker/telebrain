## ADDED Requirements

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

### Requirement: Desktop settings can complete user-client login

The settings UI SHALL provide a flow to supply Telegram API credentials (`api_id`, `api_hash`), request a login code for the operator phone number, submit the code, and when required submit a 2FA password. On success the system SHALL persist a session on the local machine, separate from the bot token, and SHALL surface a connected status in the settings UI without echoing raw session secrets back to the page.

#### Scenario: Successful login persists session

- **WHEN** the operator completes the settings login flow with valid credentials and code
- **THEN** a user-client session file or equivalent secret is stored locally
- **THEN** the settings UI shows the client as connected
- **THEN** the settings API response does not include the raw session payload

#### Scenario: 2FA required

- **WHEN** Telegram requires a cloud password after the login code
- **THEN** the settings UI accepts the password as the next step
- **THEN** a successful password submission completes login as above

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

