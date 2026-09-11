# telegram-document-upload Specification

## Purpose

TBD - created by archiving change 'telegram-document-upload'. Update Purpose after archive.

## Requirements

### Requirement: Document Attachment Ingestion
The Telegram agent bot SHALL accept messages containing a `document` attachment from senders that pass the existing chat / sender / thread allow-list checks, and SHALL NOT parse the attachment's contents. The bot SHALL continue to discard messages containing other non-text media (photo, sticker, etc.) unchanged.

#### Scenario: Allow-listed sender uploads a document
- **WHEN** a message with a `document` attachment arrives from a sender that is in the chat's allow list, in an allowed thread
- **THEN** the bot downloads the document and makes it available to the agent session without parsing the file's contents

#### Scenario: Non-allow-listed sender uploads a document
- **WHEN** a message with a `document` attachment arrives from a chat, sender, or thread that fails the existing allow-list checks
- **THEN** the bot discards the message and does not download the file

#### Scenario: Photo attachment is unaffected
- **WHEN** a message contains a `photo` attachment and no text
- **THEN** the bot discards the message, unchanged from prior behavior


<!-- @trace
source: telegram-document-upload
updated: 2026-09-11
code:
  - src/chat/mod.rs
  - src/chat/telegram.rs
  - src/sessions.rs
  - src/brain.rs
-->

---
### Requirement: Document Storage Location and Naming
The bot SHALL store a downloaded document under a `.brain/temp` directory located at the current session's working directory (the project path when the session is bound to a project, otherwise the bot's default working directory), using the originating message ID as a filename prefix to avoid collisions.

#### Scenario: File stored under session working directory
- **WHEN** a message with id `12345` and document `report.pdf` is accepted for a session bound to project path `E:\proj`
- **THEN** the bot writes the file to `E:\proj\.brain\temp\12345_report.pdf`

##### Example: filename prefixing avoids collisions
| Message ID | Original file name | Stored file name |
| ---------- | ------------------- | ----------------- |
| 12345 | report.pdf | 12345_report.pdf |
| 12346 | report.pdf | 12346_report.pdf |

#### Scenario: Document has no original file name
- **WHEN** the accepted document has no sender-provided file name
- **THEN** the bot SHALL use the document's file_unique_id as the stored filename


<!-- @trace
source: telegram-document-upload
updated: 2026-09-11
code:
  - src/chat/mod.rs
  - src/chat/telegram.rs
  - src/sessions.rs
  - src/brain.rs
-->

---
### Requirement: Attachment Notice in Agent Prompt
The bot SHALL prepend a one-line notice to the agent prompt text identifying the uploaded file by its path relative to the session working directory when the download succeeds, and SHALL prepend a failure notice instead when the download fails, without aborting the prompt turn.

#### Scenario: Successful download notice
- **WHEN** a document is successfully downloaded to `.brain\temp\12345_report.pdf` relative to the session working directory
- **THEN** the agent prompt text SHALL begin with the line `[使用者上傳了檔案：.brain\temp\12345_report.pdf]`, followed by any caption text from the same message

#### Scenario: Failed download notice
- **WHEN** the download of an accepted document fails
- **THEN** the agent prompt text SHALL begin with the line `[附件下載失敗，agent 看不到這份檔案]` and the bot SHALL still send the prompt to the agent session for this turn

<!-- @trace
source: telegram-document-upload
updated: 2026-09-11
code:
  - src/chat/mod.rs
  - src/chat/telegram.rs
  - src/sessions.rs
  - src/brain.rs
-->