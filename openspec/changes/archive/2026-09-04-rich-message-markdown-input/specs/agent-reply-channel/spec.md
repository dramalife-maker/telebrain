## MODIFIED Requirements

### Requirement: ChatAdapter delivers replies using the requested format

`ChatAdapter.send()` and `ChatAdapter.edit()` SHALL accept a `format` parameter of `"plain"`, `"markdown"`, `"html"`, or `"richMessage"`, defaulting to `"plain"`. The Telegram implementation SHALL translate `"markdown"` into MarkdownV2 parse mode and `"html"` into HTML parse mode, SHALL omit parse mode for `"plain"`, and SHALL use the `sendRichMessage` path for `"richMessage"`. For `"richMessage"`, the Telegram implementation SHALL set exactly one of `rich_message.blocks` or `rich_message.markdown` according to the rich-message-blocks detection rules (trimmed text starting with `[` selects blocks; otherwise markdown). This rich-message markdown field is Telegram Rich Markdown and MUST NOT be confused with the MarkdownV2 parse mode used for `"markdown"`.

#### Scenario: Markdown format maps to MarkdownV2

- **WHEN** `ChatAdapter.send()` is called with `format="markdown"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to MarkdownV2

#### Scenario: HTML format maps to HTML parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="html"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to HTML

#### Scenario: Plain format sends without a parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="plain"` or no `format` argument
- **THEN** the underlying Telegram call is made without a `parse_mode`

#### Scenario: RichMessage non-array text uses sendRichMessage markdown

- **WHEN** `ChatAdapter.send()` is called with `format="richMessage"` and text that does not start with `[` after trimming
- **THEN** the underlying call is `sendRichMessage` with `rich_message.markdown` set and without `rich_message.blocks`
