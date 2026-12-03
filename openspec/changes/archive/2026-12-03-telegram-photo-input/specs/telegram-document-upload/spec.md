## MODIFIED Requirements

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
