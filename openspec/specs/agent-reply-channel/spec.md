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

The system SHALL expose MCP tools `send_message(chat_id, thread_id, text, format)` and `send_file(chat_id, thread_id, path, caption)`. Text an agent emits as ordinary streamed output SHALL NOT be treated as a reply to the user. A text reply SHALL only be delivered to Telegram when the agent calls `send_message`. A file SHALL only be delivered when the agent calls `send_file`. Calling `send_file` without `send_message` SHALL still count as a produced reply (no empty-reply fallback text).

#### Scenario: Streamed text alone produces no reply

- **WHEN** an agent session emits text chunks during a turn and never calls `send_message` or `send_file`
- **THEN** no reply derived from those text chunks is sent to Telegram

#### Scenario: Calling send_message delivers the reply

- **WHEN** an agent calls `send_message` with `chat_id`, `thread_id`, and `text`
- **THEN** the system delivers `text` to that chat/thread on Telegram

#### Scenario: Calling send_file delivers a document

- **WHEN** an agent calls `send_file` with `chat_id`, `thread_id`, and a path under a registered enabled project
- **THEN** the system delivers that file to that chat/thread as a Telegram document


<!-- @trace
source: mcp-send-file
updated: 2026-08-18
code:
  - src/scheduler.rs
  - src/projects.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/chat/mod.rs
  - src/db/userdata.rs
-->

---
### Requirement: Reply format defaults to plain and resets every turn

`send_message` SHALL accept a `format` argument restricted to `"plain"`, `"html"`, or `"richMessage"`. When `format` is omitted, the system SHALL treat it as `"plain"`. A format choice made in one turn SHALL NOT carry over to any later turn of the same session. The value `"markdown"` SHALL be accepted as an alias for `"richMessage"` (stored and delivered as `"richMessage"` / Telegram Rich Markdown via `sendRichMessage`); it SHALL NOT use MarkdownV2 parse mode.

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

#### Scenario: markdown format aliases to richMessage

- **WHEN** an agent calls `send_message` with `format="markdown"`
- **THEN** the call is accepted
- **AND** the queued reply format is `"richMessage"`
- **AND** delivery uses the rich-message path (not MarkdownV2 parse mode)


<!-- @trace
source: restore-html-message-format
updated: 2026-09-04
code:
  - src/mcp/tools.rs
  - src/scheduler.rs
  - src/brain.rs
  - src/mcp/relay.rs
-->

---
### Requirement: ChatAdapter delivers replies using the requested format

`ChatAdapter.send()` and `ChatAdapter.edit()` SHALL accept a `format` parameter of `"plain"`, `"markdown"`, `"html"`, or `"richMessage"`, defaulting to `"plain"`. The Telegram implementation SHALL translate `"html"` into HTML parse mode, SHALL omit parse mode for `"plain"`, and SHALL use the `sendRichMessage` path for both `"richMessage"` and `"markdown"`. For that rich-message path, the Telegram implementation SHALL set exactly one of `rich_message.blocks` or `rich_message.markdown` according to the rich-message-blocks detection rules (trimmed text starting with `[` selects blocks; otherwise markdown). The value `"markdown"` SHALL NOT use MarkdownV2 parse mode.

#### Scenario: Markdown format aliases to sendRichMessage

- **WHEN** `ChatAdapter.send()` is called with `format="markdown"`
- **THEN** the underlying Telegram call is `sendRichMessage` (not `sendMessage` with MarkdownV2)

#### Scenario: HTML format maps to HTML parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="html"`
- **THEN** the underlying Telegram call is made with `parse_mode` set to HTML

#### Scenario: Plain format sends without a parse mode

- **WHEN** `ChatAdapter.send()` is called with `format="plain"` or no `format` argument
- **THEN** the underlying Telegram call is made without a `parse_mode`

#### Scenario: RichMessage non-array text uses sendRichMessage markdown

- **WHEN** `ChatAdapter.send()` is called with `format="richMessage"` and text that does not start with `[` after trimming
- **THEN** the underlying call is `sendRichMessage` with `rich_message.markdown` set and without `rich_message.blocks`


<!-- @trace
source: rich-message-markdown-input
updated: 2026-09-04
code:
  - src/chat/rich_message.rs
  - src/scheduler.rs
  - src/chat/mod.rs
  - src/brain.rs
  - src/chat/telegram.rs
  - src/mcp/tools.rs
-->

---
### Requirement: send_message relays through the owning process rather than calling Telegram directly

`send_message` and `send_file` SHALL be registered on the existing `telebrain-mcp` server; the system SHALL NOT run a second, Telegram-specific MCP server. A `send_message` call SHALL store `(text, format)` in memory on the `telebrain-mcp` process, keyed by `(chat_id, thread_id)`, without persisting it to a database. A `send_file` call SHALL append `(path, caption)` to that same keyed entry's file list. The process that owns the session for that `(chat_id, thread_id)` SHALL retrieve and remove that entry after its turn completes, via an internal HTTP route on the same server, protected by the same bearer-token authentication as the existing MCP tool calls. The JSON payload SHALL include `text`, `format`, and `files`.

#### Scenario: Owning process retrieves and consumes the relayed reply

- **WHEN** `send_message` has stored a reply for `(chat_id, thread_id)`
- **AND** the process owning that session's turn queries the internal relay route for that key
- **THEN** the reply is returned to the caller
- **AND** the entry is removed from the relay store

#### Scenario: No relayed reply is a distinguishable state

- **WHEN** the owning process queries the internal relay route for a `(chat_id, thread_id)` with no stored entry
- **THEN** the response signals "no pending reply", distinct from a reply whose text is an empty string

#### Scenario: send_file is retrieved with send_message on the same key

- **WHEN** an agent calls `send_file` then `send_message` for the same `(chat_id, thread_id)`
- **AND** the owning process queries the relay route
- **THEN** the payload contains the message text and the file list
- **AND** the entry is removed


<!-- @trace
source: mcp-send-file
updated: 2026-08-18
code:
  - src/scheduler.rs
  - src/projects.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/chat/mod.rs
  - src/db/userdata.rs
-->

---
### Requirement: send_message does not re-validate the chat allowlist

`send_message` and `send_file` SHALL NOT check `chat_id` against `config.chat.allowed`. The system SHALL rely on the existing allowlist check performed when a message or slash command is first received, since any session capable of eventually delivering a `send_message` or `send_file` result already originated from an allowed chat.

#### Scenario: No second allowlist check on send_message

- **WHEN** `send_message` is called with a `chat_id` that belongs to an active, allowed session
- **THEN** the tool call is not rejected for allowlist reasons

#### Scenario: No second allowlist check on send_file

- **WHEN** `send_file` is called with a `chat_id` that belongs to an active, allowed session
- **THEN** the tool call is not rejected for allowlist reasons


<!-- @trace
source: mcp-send-file
updated: 2026-08-18
code:
  - src/scheduler.rs
  - src/projects.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/chat/mod.rs
  - src/db/userdata.rs
-->

---
### Requirement: A finished turn without a send_message call still produces a reply

When a session's turn ends (successfully, on timeout, or on error) and no `send_message` and no `send_file` call was relayed for it, the system SHALL still send a reply to the user: for a task topic, the existing completion report (including status and audit information) SHALL be sent with a fallback body indicating no reply was received from the agent; for a general conversation turn, a fixed fallback message SHALL be sent. When only `send_file` was relayed, the system SHALL NOT use that empty-reply fallback body.

#### Scenario: Task topic falls back to the completion report

- **WHEN** an Executor-run task finishes and no `send_message` call and no `send_file` call was relayed during that run
- **THEN** the system sends a completion report containing status and audit information, with a fallback body noting the agent produced no reply

#### Scenario: General conversation falls back to a fixed message

- **WHEN** a general-conversation turn finishes and no `send_message` call and no `send_file` call was relayed during that turn
- **THEN** the system sends a fixed fallback reply to the user

#### Scenario: File-only turn skips empty-reply fallback

- **WHEN** a general-conversation turn finishes with relayed files and empty text
- **THEN** the user receives the documents
- **AND** the system does not send the fixed empty-reply fallback as the only content


<!-- @trace
source: mcp-send-file
updated: 2026-08-18
code:
  - src/scheduler.rs
  - src/projects.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/chat/mod.rs
  - src/db/userdata.rs
-->

---
### Requirement: send_file accepts only files inside registered projects

`send_file` SHALL require a non-empty `path` that canonicalizes to an existing regular file whose resolved path is under an enabled row in `projects`. Paths outside every enabled project, missing files, directories, and files larger than 50 MiB SHALL fail the tool call without enqueueing a relay entry. Caption is optional; when longer than 1024 characters the system SHALL truncate it. Delivery SHALL use Telegram `sendDocument`.

#### Scenario: File inside a project is queued

- **GIVEN** enabled project `demo` with path `D:\work\demo` and file `D:\work\demo\out.pdf` exists and is at most 50 MiB
- **WHEN** `send_file` is called with that path
- **THEN** the relay for that chat/thread includes that file

#### Scenario: Path outside projects is rejected

- **WHEN** `send_file` is called with a path that is not under any enabled project
- **THEN** the tool returns an error
- **AND** no relay file entry is stored

<!-- @trace
source: mcp-send-file
updated: 2026-08-18
code:
  - src/scheduler.rs
  - src/projects.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/chat/mod.rs
  - src/db/userdata.rs
-->