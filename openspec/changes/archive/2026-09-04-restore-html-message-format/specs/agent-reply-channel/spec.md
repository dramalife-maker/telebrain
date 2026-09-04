## MODIFIED Requirements

### Requirement: Reply format defaults to plain and resets every turn

`send_message` SHALL accept a `format` argument restricted to `"plain"`, `"markdown"`, `"html"`, or `"richMessage"`. When `format` is omitted, the system SHALL treat it as `"plain"`. A format choice made in one turn SHALL NOT carry over to any later turn of the same session.

#### Scenario: Omitted format defaults to plain

- **WHEN** `send_message` is called without a `format` argument
- **THEN** the reply is sent as plain text

#### Scenario: Format does not persist across turns

- **WHEN** an agent calls `send_message` with `format="html"` in one turn
- **AND** calls `send_message` again in the next turn without specifying `format`
- **THEN** the second reply is sent as plain text

#### Scenario: HTML format is accepted by send_message

- **WHEN** an agent calls `send_message` with `format="html"` and well-formed Telegram HTML text
- **THEN** the call is accepted by the format allowlist and the reply is delivered with HTML parse mode

### Requirement: ChatAdapter delivers replies using the requested format

`ChatAdapter.send()` and `ChatAdapter.edit()` SHALL accept a `format` parameter of `"plain"`, `"markdown"`, `"html"`, or `"richMessage"`, defaulting to `"plain"`. The Telegram implementation SHALL translate `"markdown"` into MarkdownV2 parse mode and `"html"` into HTML parse mode, SHALL omit parse mode for `"plain"`, and SHALL use the rich-message send path for `"richMessage"`.

#### Scenario: Markdown format maps to MarkdownV2

- **WHEN** `ChatAdapter.send()` is called with `format="markdown"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to MarkdownV2

#### Scenario: HTML format maps to HTML parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="html"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to HTML

#### Scenario: Plain format sends without a parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="plain"` or no `format` argument
- **THEN** the underlying Telegram call is made without a `parse_mode`

