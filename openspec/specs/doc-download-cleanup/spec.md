# doc-download-cleanup Specification

## Purpose

TBD - created by archiving change 'doc-download-cleanup'. Update Purpose after archive.

## Requirements

### Requirement: Download Recording
The bot SHALL record a `doc_downloads` entry for every Telegram document successfully downloaded under `telegram-document-upload`, capturing the chat, thread, originating message, stored file name, absolute file path, and the Telegram `file_id` of the source document.

#### Scenario: Successful download is recorded
- **WHEN** a document is successfully downloaded to `.brain\temp\12345_report.pdf` for chat `100`, thread `None`, message `12345`
- **THEN** a `doc_downloads` row is created with `chat_id=100`, `message_id=12345`, `file_name=12345_report.pdf`, the file's absolute path, the source document's Telegram `file_id`, and `deleted=0`

#### Scenario: Recording failure does not affect the upload notice
- **WHEN** the download succeeds but writing the `doc_downloads` row fails
- **THEN** the agent prompt still receives the successful-upload notice for that document, and the failure is only logged


<!-- @trace
source: doc-download-cleanup
updated: 2026-09-11
code:
  - src/chat/telegram.rs
  - src/config.rs
  - src/doc_downloads.rs
  - src/db/settings.rs
  - src/main.rs
  - src/db/store.rs
  - src/db/schema.sql
  - src/lib.rs
  - src/chat/mod.rs
  - src/brain.rs
-->

---
### Requirement: Retention-Based Cleanup
The bot SHALL run a background sweep at a fixed interval that deletes the on-disk file for any `doc_downloads` entry whose `downloaded_at` is older than the configured retention period and whose `deleted` flag is still `0`, marking the entry `deleted=1` with a `deleted_at` timestamp while preserving the database row.

#### Scenario: Expired entry is cleaned up
- **WHEN** the cleanup sweep runs and finds a `doc_downloads` entry with `deleted=0` whose `downloaded_at` is older than the configured retention period
- **THEN** the bot deletes the file at that entry's `absolute_path` and updates the entry to `deleted=1` with `deleted_at` set, without deleting the row itself

#### Scenario: Non-expired entry is left untouched
- **WHEN** the cleanup sweep runs and finds a `doc_downloads` entry with `deleted=0` whose `downloaded_at` is within the configured retention period
- **THEN** the bot leaves that entry unchanged


<!-- @trace
source: doc-download-cleanup
updated: 2026-09-11
code:
  - src/chat/telegram.rs
  - src/config.rs
  - src/doc_downloads.rs
  - src/db/settings.rs
  - src/main.rs
  - src/db/store.rs
  - src/db/schema.sql
  - src/lib.rs
  - src/chat/mod.rs
  - src/brain.rs
-->

---
### Requirement: Idempotent Missing-File Handling
The cleanup sweep SHALL treat an already-missing file as a successful cleanup outcome rather than an error, so a file removed outside the sweep (or already cleaned in a prior run) does not block processing of other expired entries.

#### Scenario: File already missing from disk
- **WHEN** the cleanup sweep attempts to delete the file for an expired entry and the file does not exist at `absolute_path`
- **THEN** the bot marks the entry `deleted=1` with `deleted_at` set, without raising an error or halting the sweep


<!-- @trace
source: doc-download-cleanup
updated: 2026-09-11
code:
  - src/chat/telegram.rs
  - src/config.rs
  - src/doc_downloads.rs
  - src/db/settings.rs
  - src/main.rs
  - src/db/store.rs
  - src/db/schema.sql
  - src/lib.rs
  - src/chat/mod.rs
  - src/brain.rs
-->

---
### Requirement: Configurable Retention Period
The retention period used by the cleanup sweep SHALL default to 168 hours (7 days) and SHALL be adjustable through the existing settings storage path, taking effect on the next sweep after being changed.

#### Scenario: Default retention applies when unset
- **WHEN** no retention period has been explicitly configured
- **THEN** the cleanup sweep treats entries older than 168 hours as expired

#### Scenario: Changed retention takes effect on next sweep
- **WHEN** the configured retention period is changed between two sweep runs
- **THEN** the next sweep run uses the updated retention period to determine which entries are expired

<!-- @trace
source: doc-download-cleanup
updated: 2026-09-11
code:
  - src/chat/telegram.rs
  - src/config.rs
  - src/doc_downloads.rs
  - src/db/settings.rs
  - src/main.rs
  - src/db/store.rs
  - src/db/schema.sql
  - src/lib.rs
  - src/chat/mod.rs
  - src/brain.rs
-->