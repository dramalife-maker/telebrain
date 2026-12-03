# telegram-document-upload Specification

## Purpose

TBD - created by archiving change 'telegram-document-upload'. Update Purpose after archive.

## Requirements

### Requirement: Document Attachment Ingestion
The Telegram agent bot SHALL accept messages containing a `document` or a `photo` attachment from senders that pass the existing chat / sender / thread allow-list checks, and SHALL NOT parse the attachment's contents. For a `photo` the bot SHALL download the largest size Telegram offers and store it like a document, named `<message id>_photo.jpg`. A message with a photo and no text SHALL still start a turn. Messages of the same `media_group_id` from the same chat and thread SHALL be collected for about 2 seconds after the last one arrives and SHALL start a single turn carrying every attachment of the group and the text of the group. The bot SHALL continue to discard messages containing other non-text media (sticker, video, etc.) unchanged; an animation that Telegram also delivers as a document SHALL keep being handled as a document.

#### Scenario: Allow-listed sender uploads a document
- **WHEN** a message with a `document` attachment arrives from a sender that is in the chat's allow list, in an allowed thread
- **THEN** the bot downloads the document and makes it available to the agent session without parsing the file's contents

#### Scenario: Non-allow-listed sender uploads a document
- **WHEN** a message with a `document` attachment arrives from a chat, sender, or thread that fails the existing allow-list checks
- **THEN** the bot discards the message and does not download the file

#### Scenario: Photo without text starts a turn
- **WHEN** an allow-listed sender sends a `photo` with no caption as message `555`
- **THEN** the bot stores the largest size as `.brain\temp\555_photo.jpg` and starts a turn

#### Scenario: Album becomes one turn
- **WHEN** three photos with the same `media_group_id` arrive within one second and the first has the caption `看這三張`
- **THEN** exactly one turn starts, with three image notice lines followed by `看這三張`

#### Scenario: Sticker is still discarded
- **WHEN** a message contains only a `sticker`
- **THEN** the bot discards the message, unchanged from prior behavior


<!-- @trace
source: telegram-photo-input
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/attachment/command/receive.go
  - application/brain/query/hello.go
  - application/scheduledraft/scheduledraft.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/settings/query/get_assistant_name.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - controllers/scheduledraft/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/todotype/controller.go
  - docs/design/frontend.md
  - domain/agent/agent.go
  - domain/attachment/attachment.go
  - domain/chat/message.go
  - domain/scheduledraft/scheduledraft.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/commands.go
  - services/conversation/service.go
  - services/telegram/album.go
  - services/telegram/client.go
  - services/telegram/dispatcher.go
  - views/index.html
  - views/js/core/assistant-name.js
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/thread.js
  - views/js/schedule/automation.js
  - views/js/schedule/create.js
  - views/js/settings/actions.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/checklist.js
  - views/js/shell/status.js
tests:
  - application/attachment/unit_test/command/receive_photo_test.go
  - application/attachment/unit_test/command/receive_test.go
  - application/brain/unit_test/query/hello_test.go
  - application/scheduledraft/unit_test/display_name_test.go
  - application/scheduledraft/unit_test/draft_test.go
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/batch2_helpers_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - contract-tests/commands_test.go
  - contract-tests/document_test.go
  - contract-tests/summary_test.go
  - controllers/scheduledraft/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/display_name_test.go
  - controllers/setup/save_inbox_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/todotype/controller_leak_test.go
  - controllers/todotype/controller_test.go
  - controllers/todotype/display_name_test.go
  - domain/attachment/attachment_test.go
  - domain/scheduledraft/scheduledraft_test.go
  - domain/settings/display_name_test.go
  - domain/settings/registry_test.go
  - services/agent/codex/image_test.go
  - services/brain/advice_test.go
  - services/brain/attachment_test.go
  - services/brain/brain_test.go
  - services/brain/display_name_test.go
  - services/brain/image_test.go
  - services/brain/reload_test.go
  - services/conversation/album_stop_test.go
  - services/conversation/attachments_test.go
  - services/conversation/commands_project_manage_test.go
  - services/conversation/commands_test.go
  - services/conversation/display_name_test.go
  - services/supervisor/hello_test.go
  - services/supervisor/supervisor_test.go
  - services/telegram/dispatcher_album_test.go
  - services/telegram/dispatcher_document_test.go
  - services/telegram/dispatcher_photo_test.go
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

The bot SHALL prepend a one-line notice to the agent prompt text identifying each uploaded file by its absolute path when the download succeeds (including a successful user-client fallback after file-too-big), and SHALL prepend a failure notice instead when the download fails, without aborting the prompt turn. A document SHALL use `[使用者上傳了檔案：<path>]` and its failure `[附件下載失敗，agent 看不到這份檔案]`; a photo SHALL use `[使用者上傳了圖片：<path>（可以直接讀取這個檔案查看圖片）]` and its failure `[圖片下載失敗，agent 看不到這張圖]`. When a turn runs on a codex backend, every successfully stored photo of the turn SHALL also be passed to codex with `--image <absolute path>`.

#### Scenario: Successful download notice

- **WHEN** a document is successfully downloaded to `.brain\temp\12345_report.pdf` relative to the session working directory
- **THEN** the agent prompt text SHALL begin with the line `[使用者上傳了檔案：<absolute path of the session working directory>\.brain\temp\12345_report.pdf]`, followed by any caption text from the same message

#### Scenario: Photo notice

- **WHEN** a photo is stored as `.brain\temp\555_photo.jpg`
- **THEN** the agent prompt text SHALL begin with the line `[使用者上傳了圖片：<absolute path of the session working directory>\.brain\temp\555_photo.jpg（可以直接讀取這個檔案查看圖片）]`

#### Scenario: Failed download notice

- **WHEN** the download of an accepted document fails (Bot API failure that is not file-too-big, or file-too-big with fallback unavailable or also failed)
- **THEN** the agent prompt text SHALL begin with the line `[附件下載失敗，agent 看不到這份檔案]` and the bot SHALL still send the prompt to the agent session for this turn

#### Scenario: Codex receives the image

- **GIVEN** the brain agent runs on codex
- **WHEN** a turn carries the stored photo `.brain\temp\555_photo.jpg`
- **THEN** the codex process is started with `--image` and the absolute path of that file


<!-- @trace
source: telegram-photo-input
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/attachment/command/receive.go
  - application/brain/query/hello.go
  - application/scheduledraft/scheduledraft.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/settings/query/get_assistant_name.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - controllers/scheduledraft/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/todotype/controller.go
  - docs/design/frontend.md
  - domain/agent/agent.go
  - domain/attachment/attachment.go
  - domain/chat/message.go
  - domain/scheduledraft/scheduledraft.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/commands.go
  - services/conversation/service.go
  - services/telegram/album.go
  - services/telegram/client.go
  - services/telegram/dispatcher.go
  - views/index.html
  - views/js/core/assistant-name.js
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/thread.js
  - views/js/schedule/automation.js
  - views/js/schedule/create.js
  - views/js/settings/actions.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/checklist.js
  - views/js/shell/status.js
tests:
  - application/attachment/unit_test/command/receive_photo_test.go
  - application/attachment/unit_test/command/receive_test.go
  - application/brain/unit_test/query/hello_test.go
  - application/scheduledraft/unit_test/display_name_test.go
  - application/scheduledraft/unit_test/draft_test.go
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/batch2_helpers_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - contract-tests/commands_test.go
  - contract-tests/document_test.go
  - contract-tests/summary_test.go
  - controllers/scheduledraft/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/display_name_test.go
  - controllers/setup/save_inbox_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/todotype/controller_leak_test.go
  - controllers/todotype/controller_test.go
  - controllers/todotype/display_name_test.go
  - domain/attachment/attachment_test.go
  - domain/scheduledraft/scheduledraft_test.go
  - domain/settings/display_name_test.go
  - domain/settings/registry_test.go
  - services/agent/codex/image_test.go
  - services/brain/advice_test.go
  - services/brain/attachment_test.go
  - services/brain/brain_test.go
  - services/brain/display_name_test.go
  - services/brain/image_test.go
  - services/brain/reload_test.go
  - services/conversation/album_stop_test.go
  - services/conversation/attachments_test.go
  - services/conversation/commands_project_manage_test.go
  - services/conversation/commands_test.go
  - services/conversation/display_name_test.go
  - services/supervisor/hello_test.go
  - services/supervisor/supervisor_test.go
  - services/telegram/dispatcher_album_test.go
  - services/telegram/dispatcher_document_test.go
  - services/telegram/dispatcher_photo_test.go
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