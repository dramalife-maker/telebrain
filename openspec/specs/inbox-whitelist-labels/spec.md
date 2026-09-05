# inbox-whitelist-labels Specification

## Purpose

TBD - created by archiving change 'inbox-whitelist-labels'. Update Purpose after archive.

## Requirements

### Requirement: Inbox whitelist entries may carry a display label

Each inbox whitelist entry SHALL include a chat id and an optional display label. A null or blank-after-trim label SHALL mean no display name. Capture and listen gating SHALL use only the chat id; labels SHALL NOT affect whether a chat is whitelisted. Settings load and save SHALL round-trip labels with their chat ids.

#### Scenario: Label round-trips with chat id

- **WHEN** settings are saved with DM whitelist entry chat id `111` and label `小美`
- **AND** settings are loaded again
- **THEN** the DM whitelist contains chat id `111` with label `小美`

#### Scenario: Blank label is treated as absent

- **WHEN** settings are saved with a whitelist entry whose label is empty or whitespace-only
- **THEN** the stored label is null or absent
- **AND** listen gating for that chat id is unchanged

#### Scenario: Listen gating ignores label

- **WHEN** chat id `111` is on the DM whitelist with any label including null
- **AND** a private message arrives in chat `111`
- **THEN** capture eligibility matches id-only whitelist behavior

<!-- @trace
source: inbox-whitelist-labels
updated: 2026-09-05
code:
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/config.rs
  - src/telegram_user/receive.rs
  - src/settings/tests.rs
  - src/db/settings.rs
-->