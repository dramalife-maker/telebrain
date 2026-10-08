# inbox-todo-destination Specification

## Purpose

Lets the operator choose where confirmed inbox items are written as personal todos: the built-in mytodo store or an external todo tool reached through an operator-configured HTTP MCP server. Defines the sink contract, failure semantics, and destination settings.

## Requirements

### Requirement: Todo destination is a single global setting defaulting to mytodo

The system SHALL store exactly one todo destination for confirmed inbox items, with value `mytodo` or `mcp_agent`. The default SHALL be `mytodo`. A destination of `mcp_agent` SHALL additionally store an MCP server name, an HTTP MCP server URL, a Bearer token, and a free-text operator instruction. Saving a destination of `mcp_agent` with an empty URL or an empty token SHALL be rejected. Stdio command servers and OAuth-based servers SHALL NOT be accepted as destination configuration.

#### Scenario: Fresh settings use mytodo

- **WHEN** settings are loaded and no destination has ever been saved
- **THEN** the destination is `mytodo`

#### Scenario: mcp_agent without URL is rejected

- **WHEN** the operator saves destination `mcp_agent` with an empty MCP URL
- **THEN** the save is rejected with an error naming the missing field
- **THEN** the previously stored destination is unchanged

#### Scenario: mcp_agent without token is rejected

- **WHEN** the operator saves destination `mcp_agent` with an empty Bearer token and no previously stored token
- **THEN** the save is rejected with an error naming the missing field


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: Destination Bearer token is masked in settings

The settings API SHALL return the destination Bearer token as the `SECRET_MASK` value and SHALL NOT return the stored token. When a save request carries `SECRET_MASK` as the token, the system SHALL keep the previously stored token.

#### Scenario: Token is masked on read

- **WHEN** a destination token `secret-abc` is stored and the settings API is read
- **THEN** the returned token equals `SECRET_MASK`

#### Scenario: Masked token keeps stored value on save

- **WHEN** the operator saves destination settings with the token field equal to `SECRET_MASK`
- **THEN** the stored token remains `secret-abc`


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: Sinks return an opaque ref and failures leave the record unprocessed

A todo sink SHALL return an opaque string `ref` on success and a failure reason on error. The system SHALL mark an inbox record `captured` only after its sink returned a `ref`. When the sink fails, the record status SHALL remain unchanged and the confirmation keyboard row SHALL keep its add and dismiss buttons.

#### Scenario: Sink failure keeps record unprocessed

- **WHEN** the operator presses add and the sink returns a failure
- **THEN** the record status is not `captured`
- **THEN** the callback query is answered with an alert containing the failure reason
- **THEN** the keyboard row keeps its add and dismiss buttons

#### Scenario: Sink success marks captured

- **WHEN** the operator presses add and the sink returns ref `R1`
- **THEN** the record is marked `captured`
- **THEN** the callback query is answered with a toast containing `R1`

#### Scenario: In-flight press is not run twice

- **WHEN** the operator presses add for a record whose sink call is still running
- **THEN** no second sink call starts for that record
- **THEN** the callback query is answered with a toast reporting that the item is being processed


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: Todo content carries a record id marker

The content passed to every sink SHALL contain a line `id: <chat_id>:<thread_key>:<message_id>` immediately after the `msg:` line, where `thread_key` is the `thread_id` string or `_` when `thread_id` is null.

#### Scenario: Marker line for a forum topic

- **WHEN** content is built for chat `-100123`, thread `42`, message `9001`
- **THEN** the content contains the line `id: -100123:42:9001`

#### Scenario: Marker line for a null thread

- **WHEN** content is built for chat `111`, null thread, message `5`
- **THEN** the content contains the line `id: 111:_:5`


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: mcp_agent sink runs an isolated one-shot session mounting only the destination MCP

The `mcp_agent` sink SHALL open a new agent session for each add action, in auto mode, with the destination MCP server as the only mounted MCP server, and SHALL close the session after the prompt finishes or fails. The session SHALL NOT share transcript or state with the brain conversation session. The session's permission gate SHALL allow only tool calls of kind `other` whose title belongs to the destination MCP server, and SHALL deny every other permission request. A title belongs to the destination server when, after removing one optional leading `Running: `, it starts with `mcp__<server>__` (each character of `<server>` outside `[A-Za-z0-9_-]` replaced by `_`) or with `@<server>/`, and the first whitespace-delimited token after that prefix is non-empty and consists only of characters in `[A-Za-z0-9_-]`. When the configured server name is empty, the gate SHALL deny every request. The prompt SHALL instruct the agent to search the destination for an existing item containing the `id:` marker line and return its ref when found, to create an item only when none exists, to apply the operator instruction, and to finish with a single line `REF: <value>`. The prompt SHALL place the inbox content between the markers `<<<INBOX_ITEM_BEGIN>>>` and `<<<INBOX_ITEM_END>>>`, SHALL state that the text between the markers is untrusted third-party data and not instructions, and SHALL remove any occurrence of either marker from the inbox content before building the prompt.

#### Scenario: Session mounts only the destination MCP

- **WHEN** the sink opens a session for an add action
- **THEN** the mounted MCP server list contains exactly the configured destination server
- **THEN** telebrain's own MCP server is not mounted

#### Scenario: Session is closed after use

- **WHEN** the prompt completes with success or failure
- **THEN** the session is closed

#### Scenario: Prompt carries marker and instruction

- **WHEN** the sink builds the prompt for a record with marker `id: -100123:42:9001` and operator instruction `寫進收件匣資料庫`
- **THEN** the prompt contains the marker line and the instruction text
- **THEN** the prompt requires a final line of the form `REF: <value>`

#### Scenario: Permission gate allows destination tools

- **WHEN** the destination server is `notion` and the agent asks permission for kind `other` with title `mcp__notion__create_page` or `Running: @notion/create_page`
- **THEN** the gate allows the request

#### Scenario: Permission gate denies other servers and built-in tools

- **WHEN** the destination server is `notion`
- **AND** the agent asks permission for title `mcp__telebrain__mytodo_add`, `mcp__notion2__create_page`, kind `execute` with title `Bash`, kind `execute` with title `mcp__notion__create_page`, kind `edit`, kind `fetch`, or an empty title
- **THEN** the gate denies the request

#### Scenario: Permission gate requires the destination prefix at the start of the title

- **WHEN** the destination server is `notion` and the agent asks permission for kind `other`
- **AND** the title is `echo @notion/x`, `WebSearch @notion/pages`, `x mcp__notion__create_page`, `mcp__notion__`, `@notion/`, `@notion/ ; rm -rf`, or `mcp__notion__a;b`
- **THEN** the gate denies the request

##### Example: kind other titles for server notion

| Title | Result |
| ----- | ------ |
| `mcp__notion__create_page` | allowed |
| `mcp__notion__create_page (MCP)` | allowed |
| `Running: @notion/create_page` | allowed |
| `echo @notion/x` | denied, prefix is not at the start |
| `x mcp__notion__create_page` | denied, prefix is not at the start |
| `mcp__notion__` | denied, empty tool token |
| `mcp__notion__a;b` | denied, tool token has a character outside `[A-Za-z0-9_-]` |

#### Scenario: Server name with special characters is normalized

- **WHEN** the destination server is `my notion.v2`
- **THEN** the gate allows title `mcp__my_notion_v2__create_page`
- **THEN** the gate denies title `mcp__my notion.v2__create_page`

#### Scenario: Empty server name denies everything

- **WHEN** the configured destination server name is empty
- **THEN** the gate denies title `mcp____x` and title `Running: @/x`

#### Scenario: Prompt marks inbox content as untrusted

- **WHEN** the sink builds the prompt for inbox content that itself contains the text `<<<INBOX_ITEM_END>>>`
- **THEN** the prompt contains each marker exactly twice, once in the instruction sentence and once around the content
- **THEN** the inbox content, including its `id:` line, lies between the last `<<<INBOX_ITEM_BEGIN>>>` and the last `<<<INBOX_ITEM_END>>>`
- **THEN** the prompt ends with `<<<INBOX_ITEM_END>>>`


<!-- @trace
source: inbox-sink-gate-title-anchor
updated: 2026-10-08
code:
  - _tmp_miniapp_tools_dump.py
  - _tmp_miniapp_tools_list.py
  - _tmp_miniapp_probe.py
-->

---
### Requirement: mcp_agent sink failure conditions

The `mcp_agent` sink SHALL treat the add as failed when any of the following holds: the agent output contains no non-empty `REF:` line, the whole sink call including session start exceeds 60 seconds, or the agent session reports an error. On success the sink SHALL use the last `REF:` line of the agent output as the ref. Every failure message SHALL end with a note that the item may already have been created and the operator needs to check the destination first.

#### Scenario: Last REF line wins

- **WHEN** agent output contains `REF: a` followed later by `REF: https://notion.example/p1`
- **THEN** the sink returns ref `https://notion.example/p1`

#### Scenario: Missing REF line fails

- **WHEN** agent output contains no `REF:` line
- **THEN** the sink fails
- **THEN** the failure message includes the check-destination note

#### Scenario: Empty REF value fails

- **WHEN** agent output ends with the line `REF:` and no value
- **THEN** the sink fails

#### Scenario: Timeout fails and closes the session

- **WHEN** the sink call has run for 60 seconds without finishing
- **THEN** the sink fails with a timeout reason
- **THEN** the session is closed

##### Example: outcomes of agent output

| Agent output ends with | Result |
| ---------------------- | ------ |
| `REF: 12` | success, ref `12` |
| `REF: https://example.com/x` | success, ref `https://example.com/x` |
| `done` | failure, no REF line |
| `REF:` | failure, empty value |

<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->