## ADDED Requirements

### Requirement: User-client session file is grammers-reopenable

A successfully completed production login SHALL persist session material in a form that a grammers client can reopen on a later process start without repeating the phone-code flow. The inbox and settings "valid session" checks SHALL treat that persisted store as the session presence signal (together with the configured flag where already required). Legacy mock-only session blobs that are not grammers-reopenable SHALL NOT count as a valid production session.

#### Scenario: Reopen after restart without new code

- **WHEN** a production login has completed and written the local session store
- **AND** the process restarts with the same data directory
- **THEN** a grammers client can open that session store without requesting a new login code solely due to missing local session material

#### Scenario: Mock blob is not a valid production session

- **WHEN** the data directory contains only a non-grammers mock session blob
- **THEN** production connected / inbox-active checks do not treat it as a valid user-client session

## MODIFIED Requirements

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
