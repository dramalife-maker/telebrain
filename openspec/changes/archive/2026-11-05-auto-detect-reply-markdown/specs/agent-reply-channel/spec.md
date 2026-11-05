## MODIFIED Requirements

### Requirement: Reply format defaults to plain and resets every turn

`send_message` SHALL accept explicit `format` values "plain", "html", and "richMessage", plus "markdown" as an alias for "richMessage". When format is omitted, the system SHALL select richMessage if parsing identifies emphasis, strong emphasis, heading, link, image, list, block quote, code, table, or strikethrough; otherwise it SHALL select plain. Plain paragraphs, raw HTML, thematic breaks, escaped markers and isolated punctuation alone SHALL NOT trigger richMessage. Explicit formats SHALL override detection. Each call SHALL determine its own format independently. Markdown aliases SHALL NOT use MarkdownV2.

#### Scenario: Omitted format detects Markdown

- **WHEN** send_message is called with text "**主要翻譯：**" and no format
- **THEN** the queued format is richMessage and text is unchanged

#### Scenario: Ordinary text remains plain

- **WHEN** send_message is called with "hello" and no format
- **THEN** the queued format is plain

#### Scenario: Explicit plain preserves Markdown source

- **WHEN** send_message is called with "**主要翻譯：**" and format="plain"
- **THEN** the queued format is plain and text is unchanged

#### Scenario: Explicit formats and alias retain their semantics

- **WHEN** send_message receives an explicit format
- **THEN** html and richMessage are preserved, markdown aliases to richMessage, and xml is rejected

#### Scenario: Format does not persist across turns

- **WHEN** send_message with format="html" is followed by a call with "hello" and no format
- **THEN** the second queued format is plain

### Requirement: send_message is the only path for an agent reply to reach Telegram

The system SHALL expose MCP tools send_message(chat_id, thread_id, text, format) and send_file(chat_id, thread_id, path, caption) as the primary reply channel. When a relay reply exists, it SHALL take precedence over streamed output. Calling send_file alone SHALL count as a produced reply without the empty-reply fallback. As a compatibility fallback, when no relay reply exists, nonempty streamed text SHALL be delivered using the same Markdown detection as an omitted send_message format. Empty streamed output SHALL retain the plain empty-reply notice.

#### Scenario: Streamed Markdown fallback

- **WHEN** no relay reply exists and the agent streams "**主要翻譯：**"
- **THEN** the reply uses richMessage

#### Scenario: Streamed plain fallback

- **WHEN** no relay reply exists and the agent streams "hello"
- **THEN** the reply uses plain

#### Scenario: Calling send_message delivers the reply

- **WHEN** an agent calls send_message with chat_id, thread_id and text
- **THEN** the system delivers the relay text using its resolved format instead of streamed text

#### Scenario: Calling send_file delivers a document

- **WHEN** an agent calls send_file with a path under a registered enabled project
- **THEN** the system delivers that file without an empty-reply fallback

#### Scenario: Empty streamed fallback

- **WHEN** no relay reply exists and streamed text is blank
- **THEN** the plain empty-reply notice is preserved
