# go-attachments Specification

## Purpose

Requires the Go reimplementation's Telegram document download, agent notice, download recording and retention cleanup to behave like the Rust implementation, as verified by the seventh contract test batch and Go unit tests.

## Requirements

### Requirement: Document attachment parity

The Go implementation SHALL accept a `document` message from a sender that passes the existing allow-list checks, SHALL download it through the Bot API without parsing its contents, SHALL store it under `.brain/temp` in the session's working directory with the originating message id as a filename prefix, SHALL prepend the same attachment notice as the Rust implementation to the agent prompt (or the failure notice when the download fails), and SHALL record a `doc_downloads` row for every successful download.

#### Scenario: Document contract test

- **WHEN** `Test_Document_UploadStoresAndNotifies` runs against the Go executable
- **THEN** it passes

---
### Requirement: Download retention cleanup parity

The Go implementation SHALL run a background sweep that deletes files of `doc_downloads` rows older than the retention period (default 168 hours, adjustable through settings, effective on the next sweep), SHALL mark those rows deleted with a deletion time while keeping the rows, SHALL treat an already-missing file as a successful cleanup, and SHALL stop with the shared shutdown path.

#### Scenario: Expired download is cleaned

- **GIVEN** a `doc_downloads` row older than the retention period whose file exists, and another whose file is already missing, using an injectable clock
- **WHEN** the sweep runs
- **THEN** the existing file is deleted, both rows are marked deleted, and no error stops the sweep
