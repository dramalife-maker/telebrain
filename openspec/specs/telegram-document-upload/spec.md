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

The bot SHALL prepend a one-line notice to the agent prompt text identifying the uploaded file by its path relative to the session working directory when the download succeeds (including a successful user-client fallback after file-too-big), and SHALL prepend a failure notice instead when the download fails, without aborting the prompt turn.

#### Scenario: Successful download notice

- **WHEN** a document is successfully downloaded to `.brain\temp\12345_report.pdf` relative to the session working directory
- **THEN** the agent prompt text SHALL begin with the line `[使用者上傳了檔案：.brain\temp\12345_report.pdf]`, followed by any caption text from the same message

#### Scenario: Failed download notice

- **WHEN** the download of an accepted document fails (Bot API failure that is not file-too-big, or file-too-big with fallback unavailable or also failed)
- **THEN** the agent prompt text SHALL begin with the line `[附件下載失敗，agent 看不到這份檔案]` and the bot SHALL still send the prompt to the agent session for this turn


<!-- @trace
source: mtproto-document-fallback
updated: 2026-09-15
code:
  - src/brain.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
-->

---
### Requirement: Oversized Bot API downloads fall back to the user-client document fetch

When Bot API download of an accepted document fails because the file is too big, and a live user-client receive `Client` is published, the system SHALL fetch that same message via MTProto and write the document to the destination path already chosen for `telegram-document-upload`. For a group or supergroup message the fetch peer SHALL be `PeerId::from_bot_api_dialog_id(chat_id)`. For a private chat the fetch peer SHALL be `PeerId::from_bot_api_dialog_id(bot_user_id)`, not the Bot API `conversation_id`. The system SHALL NOT open a second grammers session file for this fetch. Bot API failures other than file-too-big SHALL NOT trigger this fallback. When no live `Client` is published, or the MTProto fetch fails, the system SHALL treat the download as failed under Attachment Notice in Agent Prompt.

#### Scenario: Group topic oversized file is saved via user client

- **WHEN** an allow-listed sender uploads a document in a group topic
- **AND** Bot API `getFile` fails with file-too-big
- **AND** a live user-client receive `Client` is published
- **THEN** telebrain writes the file to the session cwd `.brain/temp/<message_id>_<file_name>` path
- **AND** the agent prompt receives the successful-upload notice

#### Scenario: Private topic oversized file uses the bot peer

- **WHEN** an allow-listed sender uploads a document in a private-chat topic
- **AND** Bot API `getFile` fails with file-too-big
- **AND** a live user-client receive `Client` is published
- **THEN** the MTProto fetch uses the bot user peer, not the Bot API user `conversation_id`
- **AND** a successful fetch produces the same on-disk path and success notice as a Bot API download

#### Scenario: File-too-big without live user client stays failed

- **WHEN** Bot API `getFile` fails with file-too-big
- **AND** no live user-client receive `Client` is published
- **THEN** the agent prompt receives the existing failure notice
- **AND** the prompt turn still runs

#### Scenario: Non-size Bot API errors do not fall back

- **WHEN** Bot API download fails for a reason other than file-too-big
- **THEN** the system does not perform an MTProto document fetch
- **AND** the agent prompt receives the existing failure notice

##### Example: fallback trigger

| Bot API error | live Client | MTProto fetch |
| --- | --- | --- |
| `file is too big` | yes | yes |
| `file is too big` | no | no |
| other download error | yes | no |
| success | yes | no |

<!-- @trace
source: mtproto-document-fallback
updated: 2026-09-15
code:
  - src/brain.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
-->

---
### Requirement: Fallback only fetches a document proven to be the same message

The oversized document fallback SHALL fetch by message id only in channels and supergroups, where message ids are shared across accounts. In private chats and basic groups the fallback SHALL NOT fetch by the Bot API message id; an implementation SHALL either locate the message in the expected conversation by matching sender, time, file name and size, or decline and keep the failure notice. Before downloading, the implementation SHALL verify that the fetched message belongs to the expected conversation and SHALL decline otherwise.

#### Scenario: Private chat with a colliding message id

- **GIVEN** an oversized document sent to the bot in a private chat, and a user-client message in another conversation with the same numeric id
- **WHEN** the fallback runs
- **THEN** the unrelated message is not downloaded, and the agent prompt carries either the correctly matched document or the failure notice

#### Scenario: Supergroup fetch by id

- **GIVEN** an oversized document in a supergroup
- **WHEN** the fallback runs
- **THEN** it fetches that message by id through the channel API and downloads it after confirming the peer matches

<!-- @trace
source: doc-fallback-peer-guard
updated: 2026-11-24
code:
  - src/telegram_user/receive.rs
-->