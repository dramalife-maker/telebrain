## ADDED Requirements

### Requirement: Settings page exposes user-client login and status

The built-in settings page SHALL include controls to start and complete Telegram user-client login (API credentials, phone code, optional 2FA) and SHALL show whether the user client is connected or requires re-login. The page SHALL NOT display raw session secrets after login.

#### Scenario: Login section visible on settings page

- **WHEN** an operator opens `GET /settings`
- **THEN** the page includes a user-client login and connection-status section

#### Scenario: Connected status without session echo

- **WHEN** a valid user-client session exists
- **AND** the settings page loads connection status from the settings API
- **THEN** the UI shows connected
- **THEN** the API payload used by the page does not include the raw session secret

### Requirement: Settings page manages inbox whitelist, digest times, and retention

The settings page SHALL let the operator view and edit DM and group inbox whitelists, digest clock times, and retention day settings. When the user client is connected, the page SHALL allow adding whitelist entries by picking from recent dialogs. Saving SHALL persist through the settings API into SQLite-backed storage.

#### Scenario: Digest times editable in UI

- **WHEN** the operator changes digest times on the settings page and saves
- **THEN** a subsequent settings load shows the new times

#### Scenario: Recent-dialog picker requires connected client

- **WHEN** the user client is not connected
- **THEN** the recent-dialog picker is unavailable or disabled
- **WHEN** the user client is connected
- **THEN** the operator can add a whitelist entry from the recent-dialog list

