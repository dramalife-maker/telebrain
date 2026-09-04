## MODIFIED Requirements

### Requirement: Rich message supports non-media structure and text blocks

When `format` is `richMessage`, the system SHALL choose the `sendRichMessage` content field from the `text` value after trimming leading whitespace: if the first character is `[`, the system SHALL parse `text` as a JSON array of `InputRichBlock` objects and SHALL put that array in `rich_message.blocks`; otherwise the system SHALL put the text in `rich_message.markdown` (Telegram Rich Markdown, not MarkdownV2). When the blocks path is selected, accepted `type` values are: `paragraph`, `heading`, `pre`, `footer`, `divider`, `mathematical_expression`, `anchor`, `list`, `blockquote`, `expandable_blockquote`, `pullquote`, `table`, `details`, `map`, `buttons`. The system SHALL NOT accept media block types (`photo`, `video`, `audio`, `document`, `animation`, `voice_note`), `collage`, `slideshow`, or `thinking` on the blocks path; such types MUST fail deserialization. When the first character after trim is `[` but JSON parsing or block deserialization fails, the system MUST return an error and MUST NOT send the text as `rich_message.markdown` and MUST NOT call `sendRichMessage` with a silently truncated block list.

#### Scenario: Details foldable block serializes

- **WHEN** `send_message` is called with `format=richMessage` and text containing a block `{"type":"details","summary":"More","blocks":[{"type":"paragraph","text":"Hidden"}]}`
- **THEN** the outgoing `sendRichMessage` body includes a block with `type` equal to `details`, the given summary, and nested paragraph content

#### Scenario: Expandable blockquote serializes

- **WHEN** text contains `{"type":"expandable_blockquote","text":"Long quote"}`
- **THEN** the outgoing rich message includes a block with `type` equal to `expandable_blockquote`

#### Scenario: Unsupported media block type is rejected

- **WHEN** text contains a block with `type` equal to `photo`
- **THEN** deserialization fails and the system does not call `sendRichMessage` with a silently truncated block list

#### Scenario: Rich Markdown string uses markdown field

- **WHEN** `send_message` is called with `format=richMessage` and text that does not start with `[` after trimming (for example a Markdown heading and table)
- **THEN** the outgoing `sendRichMessage` body includes `rich_message.markdown` with that text and does not include `rich_message.blocks`

#### Scenario: Invalid JSON array hard-fails without markdown fallback

- **WHEN** `format` is `richMessage` and text after trim starts with `[` but is not a valid `InputRichBlock` JSON array
- **THEN** the call fails with an error and the system does not send `rich_message.markdown` for that text

##### Example: supported type tags

| type | Minimal JSON keys |
| ----- | ----------------- |
| `paragraph` | `text` |
| `heading` | `text`, `size` |
| `details` | `summary`, `blocks` |
| `expandable_blockquote` | `text` |
| `table` | `cells` |

### Requirement: Agent-facing docs guide Rich Markdown for richMessage

The brain session briefing, the `send_message` tool description, and the scheduler prompt SHALL state that `format=richMessage` uses Telegram Rich Markdown text (including foldable Markdown such as `<details>` where documented), SHALL distinguish `format=markdown` (MarkdownV2 via ordinary messages) from Rich Markdown under `richMessage`, and SHALL NOT mention JSON `InputRichBlock` arrays, block `type` schemas, or media rich blocks. Runtime MAY still accept a trimmed text starting with `[` as the blocks JSON path; agent-facing docs MUST NOT describe that path.

#### Scenario: Briefing mentions Rich Markdown and foldables without blocks schema

- **WHEN** the brain briefing text is built
- **THEN** it contains `richMessage` guidance that mentions Rich Markdown (or equivalent wording), includes foldable guidance (`<details>` and/or `details`), does not include JSON block schema examples such as `"type":"table"` or `cells`, and does not claim `photo` rich-block support
