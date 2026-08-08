# agent-reply-channel Specification

## Purpose

TBD - created by archiving change 'thread-scoped-reply-channel'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/mcp/relay.rs`（`ReplyRelay`／`send_message` 的記憶體
relay）、`src/mcp/tools.rs`（`send_message` 工具）、`src/mcp/server.rs`（relay 的 HTTP
endpoint）、`src/brain.rs`（`take_reply` 先問 relay 再退回串流文字）、`src/sessions.rs`、
`src/chat/mod.rs` + `src/chat/telegram.rs`（`ChatAdapter`／格式化送出）。

## Requirements

### Requirement: send_message is the only path for an agent reply to reach Telegram

The system SHALL expose an MCP tool `send_message(chat_id, thread_id, text, format)`. Text an agent emits as ordinary streamed output SHALL NOT be treated as a reply to the user. A reply SHALL only be delivered to Telegram when the agent calls `send_message`.

#### Scenario: Streamed text alone produces no reply

- **WHEN** an agent session emits text chunks during a turn and never calls `send_message`
- **THEN** no reply derived from those text chunks is sent to Telegram

#### Scenario: Calling send_message delivers the reply

- **WHEN** an agent calls `send_message` with `chat_id`, `thread_id`, and `text`
- **THEN** the system delivers `text` to that chat/thread on Telegram


<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->

---
### Requirement: Reply format defaults to plain and resets every turn

`send_message` SHALL accept a `format` argument restricted to `"plain"`, `"markdown"`, or `"html"`. When `format` is omitted, the system SHALL treat it as `"plain"`. A format choice made in one turn SHALL NOT carry over to any later turn of the same session.

#### Scenario: Omitted format defaults to plain

- **WHEN** `send_message` is called without a `format` argument
- **THEN** the reply is sent as plain text

#### Scenario: Format does not persist across turns

- **WHEN** an agent calls `send_message` with `format="html"` in one turn
- **AND** calls `send_message` again in the next turn without specifying `format`
- **THEN** the second reply is sent as plain text


<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->

---
### Requirement: ChatAdapter delivers replies using the requested format

`ChatAdapter.send()` and `ChatAdapter.edit()` SHALL accept a `format` parameter of `"plain"`, `"markdown"`, or `"html"`, defaulting to `"plain"`. The Telegram implementation SHALL translate `"markdown"` and `"html"` into the corresponding python-telegram-bot `parse_mode`, and SHALL omit `parse_mode` for `"plain"`.

#### Scenario: Markdown format maps to MarkdownV2

- **WHEN** `ChatAdapter.send()` is called with `format="markdown"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to MarkdownV2

#### Scenario: HTML format maps to HTML parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="html"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to HTML

#### Scenario: Plain format sends without a parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="plain"` or no `format` argument
- **THEN** the underlying Telegram call is made without a `parse_mode`


<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->

---
### Requirement: send_message relays through the owning process rather than calling Telegram directly

`send_message` SHALL be registered on the existing `telebrain-mcp` server; the system SHALL NOT run a second, Telegram-specific MCP server. A `send_message` call SHALL store `(text, format)` in memory on the `telebrain-mcp` process, keyed by `(chat_id, thread_id)`, without persisting it to a database. The process that owns the session for that `(chat_id, thread_id)` SHALL retrieve and remove that entry after its turn completes, via an internal HTTP route on the same server, protected by the same bearer-token authentication as the existing MCP tool calls.

#### Scenario: Owning process retrieves and consumes the relayed reply

- **WHEN** `send_message` has stored a reply for `(chat_id, thread_id)`
- **AND** the process owning that session's turn queries the internal relay route for that key
- **THEN** the reply is returned to the caller
- **AND** the entry is removed from the relay store

#### Scenario: No relayed reply is a distinguishable state

- **WHEN** the owning process queries the internal relay route for a `(chat_id, thread_id)` with no stored entry
- **THEN** the response signals "no pending reply", distinct from a reply whose text is an empty string


<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->

---
### Requirement: send_message does not re-validate the chat allowlist

`send_message` SHALL NOT check `chat_id` against `config.chat.allowed`. The system SHALL rely on the existing allowlist check performed when a message or slash command is first received, since any session capable of eventually delivering a `send_message` result already originated from an allowed chat.

#### Scenario: No second allowlist check on send_message

- **WHEN** `send_message` is called with a `chat_id` that belongs to an active, allowed session
- **THEN** the system does not perform an additional allowlist lookup before storing the relay entry


<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->

---
### Requirement: A finished turn without a send_message call still produces a reply

When a session's turn ends (successfully, on timeout, or on error) and no `send_message` call was relayed for it, the system SHALL still send a reply to the user: for a task topic, the existing completion report (including status and audit information) SHALL be sent with a fallback body indicating no reply was received from the agent; for a general conversation turn, a fixed fallback message SHALL be sent.

#### Scenario: Task topic falls back to the completion report

- **WHEN** an Executor-run task finishes and no `send_message` call was relayed during that run
- **THEN** the system sends a completion report containing status and audit information, with a fallback body noting the agent produced no reply

#### Scenario: General conversation falls back to a fixed message

- **WHEN** a general-conversation turn finishes and no `send_message` call was relayed during that turn
- **THEN** the system sends a fixed fallback reply to the user

<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->