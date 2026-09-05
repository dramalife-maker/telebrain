# inbox-layout Specification

## Purpose

TBD - created by archiving change 'inbox-under-brain-dir'. Update Purpose after archive.

## Requirements

### Requirement: Inbox file root lives under the brain work directory

The inbox on-disk root SHALL be `<data_dir>/.brain/inbox`, where `<data_dir>` is the parent directory of the application database file (the same parent used for the brain empty working directory `.brain`). Relative layout under that root SHALL remain `chats/`, `summaries/`, and digest state files such as `last_digest_end.utc`. The user-client session file SHALL remain outside this inbox root unless a separate change moves it.

#### Scenario: inbox_root resolves under .brain

- **WHEN** the database path is `<data_dir>/telebrain.db`
- **THEN** the inbox root path is `<data_dir>/.brain/inbox`

#### Scenario: Chat JSONL uses the new root

- **WHEN** a record is appended for chat id `111`
- **THEN** the file is created at `<data_dir>/.brain/inbox/chats/111.jsonl`


<!-- @trace
source: inbox-under-brain-dir
updated: 2026-09-05
code:
  - src/settings/state.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/inbox/runtime.rs
  - src/main.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/db/store.rs
  - inbox/last_digest_end.utc
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/inbox/summary.rs
  - AGENTS.md
-->

---
### Requirement: Legacy inbox directory migrates once when safe

On startup (or first inbox access), when the legacy directory `<data_dir>/inbox` exists with content and the new root `<data_dir>/.brain/inbox` is missing or empty, the system SHALL move the legacy tree to the new root. When the new root already has content, the system SHALL NOT overwrite it with the legacy tree.

#### Scenario: Empty new root receives legacy tree

- **WHEN** `<data_dir>/inbox/chats/1.jsonl` exists
- **AND** `<data_dir>/.brain/inbox` does not exist or is empty
- **THEN** after migration the file is available under `<data_dir>/.brain/inbox/chats/1.jsonl`

#### Scenario: Populated new root is left alone

- **WHEN** `<data_dir>/.brain/inbox` already contains files
- **AND** a legacy `<data_dir>/inbox` also exists
- **THEN** migration does not replace the new root contents with the legacy tree

<!-- @trace
source: inbox-under-brain-dir
updated: 2026-09-05
code:
  - src/settings/state.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/inbox/runtime.rs
  - src/main.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/db/store.rs
  - inbox/last_digest_end.utc
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/inbox/summary.rs
  - AGENTS.md
-->