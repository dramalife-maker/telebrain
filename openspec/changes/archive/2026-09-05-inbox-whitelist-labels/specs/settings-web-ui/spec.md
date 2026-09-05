## MODIFIED Requirements

### Requirement: Settings page manages inbox whitelist, digest times, and retention

The settings page SHALL let the operator view and edit DM and group inbox whitelist entries (chat id and optional display label), digest clock times, and retention day settings. When the user client is connected, the page SHALL allow adding whitelist entries by picking from recent dialogs, prefilling the display label from the dialog title when available. Saving SHALL persist through the settings API into SQLite-backed storage.

#### Scenario: Digest times editable in UI

- **WHEN** the operator changes digest times on the settings page and saves
- **THEN** a subsequent settings load shows the new times

#### Scenario: Recent-dialog picker requires connected client

- **WHEN** the user client is not connected
- **THEN** the recent-dialog picker is unavailable or disabled
- **WHEN** the user client is connected
- **THEN** the operator can add a whitelist entry from the recent-dialog list

#### Scenario: Whitelist editor shows id and label

- **WHEN** the operator opens the inbox settings section
- **THEN** DM and group whitelist editors expose chat id and display label fields per entry

#### Scenario: Pick prefills label from dialog title

- **WHEN** the user client is connected
- **AND** the operator picks a recent dialog that includes a title
- **THEN** the new whitelist row includes that title as the display label
