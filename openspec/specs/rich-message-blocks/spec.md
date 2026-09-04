# rich-message-blocks Specification

## Purpose

TBD - created by archiving change 'expand-rich-message-blocks'. Update Purpose after archive.

## Requirements

### Requirement: Rich message supports non-media structure and text blocks

When `format` is `richMessage`, the system SHALL accept `text` as a JSON array of `InputRichBlock` objects whose `type` is one of: `paragraph`, `heading`, `pre`, `footer`, `divider`, `mathematical_expression`, `anchor`, `list`, `blockquote`, `expandable_blockquote`, `pullquote`, `table`, `details`, `map`, `buttons`. The system SHALL serialize those blocks into a `sendRichMessage` request. The system SHALL NOT accept media block types (`photo`, `video`, `audio`, `document`, `animation`, `voice_note`), `collage`, `slideshow`, or `thinking` in this capability; such types MUST fail deserialization.

#### Scenario: Details foldable block serializes

- **WHEN** `send_message` is called with `format=richMessage` and text containing a block `{"type":"details","summary":"More","blocks":[{"type":"paragraph","text":"Hidden"}]}`
- **THEN** the outgoing `sendRichMessage` body includes a block with `type` equal to `details`, the given summary, and nested paragraph content

#### Scenario: Expandable blockquote serializes

- **WHEN** text contains `{"type":"expandable_blockquote","text":"Long quote"}`
- **THEN** the outgoing rich message includes a block with `type` equal to `expandable_blockquote`

#### Scenario: Unsupported media block type is rejected

- **WHEN** text contains a block with `type` equal to `photo`
- **THEN** deserialization fails and the system does not call `sendRichMessage` with a silently truncated block list

##### Example: supported type tags

| type | Minimal JSON keys |
| ----- | ----------------- |
| `paragraph` | `text` |
| `heading` | `text`, `size` |
| `details` | `summary`, `blocks` |
| `expandable_blockquote` | `text` |
| `table` | `cells` |


<!-- @trace
source: expand-rich-message-blocks
updated: 2026-09-04
code:
  - src/chat/rich_message.rs
  - src/scheduler.rs
  - src/chat/mod.rs
  - src/mcp/tools.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - src/mcp/relay.rs
-->

---
### Requirement: RichText fields accept plain string and nested formatting

Fields that Telegram defines as `RichText` (including paragraph text, details summary, expandable blockquote text, and table cell text) SHALL accept a JSON string, a JSON array of RichText nodes, or a typed RichText object with a `type` field. A JSON string MUST serialize back as a JSON string. Existing table payloads that use string cell `text` MUST continue to deserialize successfully.

#### Scenario: Plain string RichText round-trips as string

- **WHEN** a paragraph block has `"text":"hello"`
- **THEN** serialization emits `"text":"hello"` as a JSON string (not a typed object)

#### Scenario: Nested bold RichText serializes

- **WHEN** a paragraph block has `"text":{"type":"bold","text":"hi"}`
- **THEN** serialization emits an object with `type` equal to `bold` and nested text `hi`

#### Scenario: Legacy table cell string remains valid

- **WHEN** text is a table-only array whose cells use string `text` values (as in the previous table-only schema)
- **THEN** deserialization succeeds and `sendRichMessage` can be invoked with `type` equal to `table`


<!-- @trace
source: expand-rich-message-blocks
updated: 2026-09-04
code:
  - src/chat/rich_message.rs
  - src/scheduler.rs
  - src/chat/mod.rs
  - src/mcp/tools.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - src/mcp/relay.rs
-->

---
### Requirement: Agent-facing docs list supported rich blocks including foldables

The brain session briefing and the `send_message` tool description SHALL state that `richMessage` supports the non-media block types listed above, SHALL mention foldable blocks `details` and `expandable_blockquote`, and SHALL keep the rule that `text` is a JSON array without code fences. The docs SHALL NOT claim support for media rich blocks in this capability.

#### Scenario: Briefing mentions details or expandable_blockquote

- **WHEN** the brain briefing text is built
- **THEN** it contains `richMessage` guidance that includes `details` or `expandable_blockquote` and does not claim `photo` rich-block support

<!-- @trace
source: expand-rich-message-blocks
updated: 2026-09-04
code:
  - src/chat/rich_message.rs
  - src/scheduler.rs
  - src/chat/mod.rs
  - src/mcp/tools.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - src/mcp/relay.rs
-->