# explicit-long-term-memory Specification

## Purpose

TBD - created by archiving change 'explicit-long-term-memory'. Update Purpose after archive.

## Requirements

### Requirement: Durable memory entries are stored outside session summaries

The system SHALL persist explicit long-term memory entries in a dedicated `memories` table with at least `id`, `content`, `created_at`, and `updated_at`. The system SHALL NOT store these entries in `sessions.summary`, and SHALL NOT append per-message user or agent chat transcripts into `memories` as part of ordinary conversation handling.

#### Scenario: Memory rows are independent of sessions.summary

- **WHEN** a memory entry is created
- **THEN** it is stored as a row in `memories`
- **AND** no `sessions.summary` value is required for that write to succeed

#### Scenario: Ordinary chat does not auto-write memories

- **WHEN** a user sends a normal non-command chat message
- **THEN** the system does not insert a `memories` row solely because that message was received


<!-- @trace
source: explicit-long-term-memory
updated: 2026-08-09
code:
  - README.md
  - src/brain.rs
  - src/db/schema.sql
  - src/commands.rs
  - src/db/userdata.rs
  - src/db/store.rs
  - src/main.rs
  - src/agents/acp.rs
  - src/chat/telegram.rs
  - examples/mcp_smoke.rs
  - src/mcp/tools.rs
-->

---
### Requirement: User can manage memories via /remember

The system SHALL expose an admin slash-command family `/remember` that is handled on the deterministic command path and MUST NOT be forwarded to the brain as a normal prompt. The supported subcommands SHALL be:

- `/remember add <text>` — insert one thread-scoped memory bound to the chat/thread the command was sent from, with non-empty trimmed text
- `/remember add --global <text>` — insert one global memory (NULL chat/thread scope) with non-empty trimmed text
- `/remember list` — list memories visible from the chat/thread the command was sent from: global entries plus entries scoped to that exact chat/thread, each showing its id, content, and whether it is global
- `/remember update <id> <text>` — replace the content of the memory with that id, if and only if that id is visible in the `/remember list` result for the chat/thread the command was sent from, applying the same trimmed-empty and maximum-character checks as add; the update SHALL NOT change `chat_id` or `message_thread_id`
- `/remember remove <id>` — delete the memory with that id, if and only if that id is visible in the `/remember list` result for the chat/thread the command was sent from

The `/help` and `/start` help text SHALL mention `/remember` and its `--global` flag. Invalid usage SHALL return a usage error without changing the table.

#### Scenario: Add without flag is thread-scoped

- **WHEN** the admin user sends `/remember add 回覆要短` from chat `C` thread `T`
- **THEN** a new `memories` row is created with `chat_id = C`, `message_thread_id = T`, and that content
- **AND** the user receives a confirmation that includes the new id

#### Scenario: Add with --global is global

- **WHEN** the admin user sends `/remember add --global 回覆要短`
- **THEN** a new `memories` row is created with `chat_id` and `message_thread_id` both NULL
- **AND** the user receives a confirmation that includes the new id

#### Scenario: List shows global and own-scope ids only

- **GIVEN** a global memory, a memory scoped to chat `C` thread `T1`, and a memory scoped to chat `C` thread `T2`
- **WHEN** the admin user sends `/remember list` from chat `C` thread `T1`
- **THEN** the reply includes the global memory and the `T1`-scoped memory, each with id and content
- **AND** the reply does not include the `T2`-scoped memory
- **AND** the global memory is marked as global in the reply

#### Scenario: Update within visible scope

- **WHEN** the admin user sends `/remember update <id> 回覆要更短` for an id that is visible in `/remember list` from the chat/thread the command was sent from
- **THEN** that row's content becomes `回覆要更短`
- **AND** its scope columns are unchanged
- **AND** the user receives a confirmation

#### Scenario: Update outside visible scope is rejected like unknown id

- **WHEN** the admin user sends `/remember update <id> 新內容` for an id that exists but belongs to a different chat/thread than the one the command was sent from, and is not global
- **THEN** the system replies with the same error as an unknown id
- **AND** no row content is changed

#### Scenario: Remove within visible scope

- **WHEN** the admin user sends `/remember remove <id>` for an id that is visible in `/remember list` from the chat/thread the command was sent from
- **THEN** that row is deleted
- **AND** the user receives a confirmation

#### Scenario: Remove outside visible scope is rejected like unknown id

- **WHEN** the admin user sends `/remember remove <id>` for an id that exists but belongs to a different chat/thread than the one the command was sent from, and is not global
- **THEN** the system replies with the same error as an unknown id
- **AND** no row is deleted

#### Scenario: Unknown id is rejected

- **WHEN** the admin user sends `/remember remove` with an id that does not exist
- **THEN** the system replies with an error
- **AND** no row is deleted

#### Scenario: /remember is not forwarded to the brain

- **WHEN** the admin user sends `/remember list`
- **THEN** the command path handles it and the brain session is not prompted with that message as user chat


<!-- @trace
source: mcp-memory-update
updated: 2026-08-17
code:
  - README.md
  - src/commands.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/main.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/brain.rs
-->

---
### Requirement: Brain can manage memories via MCP tools

The telebrain MCP server SHALL expose `memory_add`, `memory_list`, `memory_update`, and `memory_remove` tools with the same durable store as `/remember`. Those tool names SHALL be included in the brain tool allowlist and permission-title generation used for the resident brain. The main-chat briefing SHALL tell the brain to use these tools for durable preferences and constraints, and SHALL distinguish them from short-lived session context.

`memory_add` SHALL always write a thread-scoped entry bound to the calling session's `chat_id` and `message_thread_id`; it SHALL NOT accept a parameter to write a global entry. `memory_list` SHALL return only global entries plus entries scoped to the calling session's exact `chat_id`/`message_thread_id`. `memory_update` SHALL only replace the `content` of an entry whose `chat_id`/`message_thread_id` exactly match the calling session's, applying the same trimmed-empty and maximum-character checks as add, and SHALL NOT change scope columns; it SHALL NOT update a global entry or an entry scoped to a different chat/thread. `memory_remove` SHALL only delete an entry whose `chat_id`/`message_thread_id` exactly match the calling session's; it SHALL NOT delete a global entry or an entry scoped to a different chat/thread.

#### Scenario: memory_add persists a thread-scoped row

- **WHEN** the brain calls `memory_add` with non-empty content from a session bound to chat `C` thread `T`
- **THEN** a `memories` row is inserted with that content, `chat_id = C`, `message_thread_id = T`
- **AND** the tool result identifies the new id

#### Scenario: memory_list returns global and own-scope entries

- **WHEN** the brain calls `memory_list` from a session bound to chat `C` thread `T`
- **THEN** the tool result includes each global entry and each entry scoped to `(C, T)`, with id, content, and whether it is global
- **AND** the tool result does not include entries scoped to a different chat or thread

#### Scenario: memory_update replaces own-scope content

- **WHEN** the brain calls `memory_update` with an id whose `chat_id`/`message_thread_id` match the calling session's and non-empty content within the max length
- **THEN** that row's content is replaced
- **AND** its scope columns are unchanged

#### Scenario: memory_update cannot update a global entry

- **WHEN** the brain calls `memory_update` with the id of a global entry
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row content is changed

#### Scenario: memory_update cannot update another thread's entry

- **WHEN** the brain calls `memory_update` with the id of an entry scoped to a different chat or thread than the calling session's
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row content is changed

#### Scenario: memory_remove deletes only the caller's own-scope entry

- **WHEN** the brain calls `memory_remove` with an id whose `chat_id`/`message_thread_id` match the calling session's
- **THEN** that row is deleted

#### Scenario: memory_remove cannot delete a global entry

- **WHEN** the brain calls `memory_remove` with the id of a global entry
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row is deleted

#### Scenario: memory_remove cannot delete another thread's entry

- **WHEN** the brain calls `memory_remove` with the id of an entry scoped to a different chat or thread than the calling session's
- **THEN** the tool result is the same "not found" error as an unknown id
- **AND** no row is deleted

#### Scenario: Allowlisted permission titles include memory tools

- **WHEN** the brain permission gate evaluates an allowlisted title for `memory_add`
- **THEN** the gate allows that ask


<!-- @trace
source: mcp-memory-update
updated: 2026-08-17
code:
  - README.md
  - src/commands.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/main.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/brain.rs
-->

---
### Requirement: New main-chat sessions receive the memory list after briefing

When telebrain opens a **new** underlying ACP session for a main-chat key (as defined by the operator home classification: with `home_thread_id` unset, `thread_id` absent / NULL; with `home_thread_id` set, the `(group_id, home)` key only) and at least one memory row is visible for that key (global entries plus entries scoped to that exact chat/thread), the system SHALL send one silent prompt turn containing that visible memory list after the main-chat briefing (and after project/thread system prompts when those apply). When no memory row is visible for that key, the system SHALL NOT send that extra turn. Non-main-chat keys (including task topics and, when home is set, `(group_id, None)`) SHALL NOT receive this memory injection. Successful resume (`is_new` false) SHALL NOT reinject the memory list solely because visible memories exist.

#### Scenario: New main-chat session is injected with global and own-scope memories

- **GIVEN** a global memory and a memory scoped to chat `C` thread `T`
- **WHEN** a new underlying ACP session is opened for main-chat key `(C, T)`
- **THEN** after system prompts and briefing, telebrain prompts the new session with both the global memory and the `(C, T)`-scoped memory
- **AND** that injection turn is not relayed to the user as a chat message

#### Scenario: New main-chat session does not receive another thread's memory

- **GIVEN** a memory scoped to chat `C` thread `T1` and no memory scoped to `(C, T2)` or global
- **WHEN** a new underlying ACP session is opened for main-chat key `(C, T2)`
- **THEN** telebrain does not send a memory-list injection turn for that session

#### Scenario: Task topics skip memory injection

- **WHEN** a new underlying ACP session is opened for a non-main-chat key
- **THEN** telebrain does not send a memory-list injection turn for that session

#### Scenario: Configured home receives injection; General on group_id does not

- **GIVEN** `group_id = G`, `home_thread_id = 42`, and at least one memory row visible for `(G, "42")`
- **WHEN** a new session opens for `(G, "42")`
- **THEN** that session receives the memory-list injection
- **WHEN** a new session opens for `(G, None)`
- **THEN** that session does not receive the memory-list injection unless a global memory row exists


<!-- @trace
source: scoped-long-term-memory
updated: 2026-08-10
code:
  - src/main.rs
  - src/db/userdata.rs
  - src/commands.rs
  - src/db/schema.sql
  - src/mcp/tools.rs
  - README.md
  - src/brain.rs
  - src/db/store.rs
-->

---
### Requirement: Memory writes enforce size limits

The system SHALL reject `memory_add`, `memory_update`, `/remember add`, and `/remember update` when trimmed content is empty, when content exceeds the implemented maximum character length, or — for add only — when the number of existing rows already in the target scope (global, or the specific chat/thread being written to) is already at the implemented maximum count (100). On rejection, no new row is inserted and no existing row content is changed. The count used for the add check SHALL be scoped: a global write SHALL be checked against the count of global rows only, and a thread-scoped write SHALL be checked against the count of rows scoped to that exact chat/thread only. Updates SHALL NOT be rejected solely because the target scope is at the maximum entry count.

#### Scenario: Over-limit add is rejected for the target scope only

- **GIVEN** the global scope is already at the maximum entry count, and a specific chat/thread scope is not
- **WHEN** the user or brain attempts to add another global memory
- **THEN** the operation fails with an error result
- **AND** the global row count is unchanged
- **WHEN** the user or brain attempts to add a memory scoped to that chat/thread
- **THEN** the operation succeeds

#### Scenario: Over-limit update is not rejected for count

- **GIVEN** a scope is already at the maximum entry count and memory id `N` exists in that scope
- **WHEN** the user or brain updates id `N` with valid non-empty content within the max length
- **THEN** the operation succeeds
- **AND** the row count is unchanged

##### Example: guardrails

| input | result |
| ----- | ------ |
| empty / whitespace-only content | rejected |
| content longer than max chars | rejected |
| add when target scope is at max count (100) | rejected |
| add when a different scope is at max count but target scope is not | accepted |
| update when target scope is at max count | accepted if content valid |


<!-- @trace
source: mcp-memory-update
updated: 2026-08-17
code:
  - README.md
  - src/commands.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/main.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/brain.rs
-->

---
### Requirement: Successful add notifies a live main-chat session when present

When a memory entry is successfully created, the system SHALL silently prompt live main-chat sessions (per the operator home classification) with a short notice that includes the new memory content, scoped as follows: if the new entry is global, every currently live main-chat session SHALL be notified; if the new entry is thread-scoped, only the live main-chat session whose `chat_id`/`message_thread_id` exactly match the new entry's SHALL be notified, and no other session SHALL be notified. The system SHALL NOT notify non-main-chat sessions as part of this path.

#### Scenario: Global add notifies every live main chat

- **GIVEN** live main-chat sessions for `(C1, None)` and `(C2, None)`
- **WHEN** a global memory is added
- **THEN** both sessions receive a silent prompt naming the new memory content

#### Scenario: Thread-scoped add notifies only the matching session

- **GIVEN** live main-chat sessions for `(C1, None)` and `(C2, None)`
- **WHEN** a memory scoped to chat `C1` thread `None` is added
- **THEN** only the `(C1, None)` session receives a silent prompt naming the new memory content
- **AND** the `(C2, None)` session does not receive it

#### Scenario: Thread-scoped add with no live matching session notifies nobody

- **GIVEN** no live session exists for chat `C3` thread `None`
- **WHEN** a memory scoped to chat `C3` thread `None` is added
- **THEN** no session receives a notify prompt for that add

#### Scenario: Live topic is not notified

- **WHEN** a memory is added while only a non-main-chat session is live
- **THEN** that session does not receive the memory-added notify prompt

#### Scenario: Notify targets configured home, not General, when home is set

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **AND** live sessions exist for both `(G, "42")` and `(G, None)`
- **WHEN** a global memory is added
- **THEN** only `(G, "42")` receives the memory-added notify prompt


<!-- @trace
source: scoped-long-term-memory
updated: 2026-08-10
code:
  - src/main.rs
  - src/db/userdata.rs
  - src/commands.rs
  - src/db/schema.sql
  - src/mcp/tools.rs
  - README.md
  - src/brain.rs
  - src/db/store.rs
-->

---
### Requirement: Memory entries carry a chat/thread scope

The system SHALL store each `memories` row with a nullable `chat_id` and a nullable `message_thread_id`. A row with `chat_id IS NULL` SHALL be a global entry, and in that case `message_thread_id` SHALL also be NULL. A row with `chat_id` set SHALL be a thread-scoped entry, bound to that exact `(chat_id, message_thread_id)` pair.

#### Scenario: Global entry has NULL scope columns

- **WHEN** a memory entry is created as global
- **THEN** its `chat_id` and `message_thread_id` columns are both NULL

#### Scenario: Thread-scoped entry stores the writing chat and thread

- **WHEN** a memory entry is created as thread-scoped from chat `C` and thread `T`
- **THEN** its `chat_id` column is `C` and its `message_thread_id` column is `T`

<!-- @trace
source: scoped-long-term-memory
updated: 2026-08-10
code:
  - src/main.rs
  - src/db/userdata.rs
  - src/commands.rs
  - src/db/schema.sql
  - src/mcp/tools.rs
  - README.md
  - src/brain.rs
  - src/db/store.rs
-->

---
### Requirement: Memory content can be updated in place

The system SHALL provide a store operation that updates only the `content` of an existing `memories` row identified by id. The update SHALL apply the same trimmed-empty and maximum-character checks as add. The update SHALL NOT change `chat_id` or `message_thread_id`. Updating a missing id SHALL fail without inserting a row.

#### Scenario: Successful content update

- **GIVEN** memory id `3` exists with content `短回覆` and a non-null chat scope
- **WHEN** content is updated to `回覆要更短`
- **THEN** id `3` has content `回覆要更短`
- **AND** its scope columns are unchanged

#### Scenario: Empty update rejected

- **GIVEN** memory id `3` exists
- **WHEN** content is updated to whitespace only
- **THEN** the operation fails
- **AND** the stored content is unchanged

##### Example: guardrails

| input | result |
| ----- | ------ |
| non-empty content within max chars | accepted |
| empty / whitespace-only | rejected |
| longer than max chars | rejected |
| unknown id | rejected |


<!-- @trace
source: desktop-memory-editor
updated: 2026-08-15
code:
  - src/settings/page.html
  - src/settings/tests.rs
  - src/db/userdata.rs
  - src/settings/handlers.rs
  - src/settings/state.rs
  - src/main.rs
-->

---
### Requirement: Desktop admin can list and delete any memory

The system SHALL provide a store operation that lists every `memories` row ordered by id, and a delete-by-id operation that removes a row regardless of global or thread scope. These operations are for the desktop memory API. Existing scoped `list_memories` and `remove_memory` behavior for `/remember` and MCP SHALL remain unchanged. The list-all operation SHALL additionally derive a `chat_label` value per row by looking up the row's `chat_id` in `chat_allowed.label`; a global row, or a row whose `chat_id` has no matching `chat_allowed` entry, or one whose matching entry has an empty label, SHALL have `chat_label` be `None`.

#### Scenario: List all includes foreign thread rows

- **GIVEN** global memory `G`, chat `C` thread `T1` memory `A`, and chat `C` thread `T2` memory `B`
- **WHEN** list-all runs
- **THEN** the result includes `G`, `A`, and `B`

#### Scenario: Delete-by-id removes a global row

- **GIVEN** a global memory with id `9`
- **WHEN** delete-by-id runs for `9`
- **THEN** that row is removed
- **AND** MCP `memory_remove` scoped rules are otherwise unchanged for other callers

#### Scenario: List-all includes the chat label when one exists

- **GIVEN** a `chat_allowed` entry for chat `C` with label `工程群`, and a memory scoped to chat `C`
- **WHEN** list-all runs
- **THEN** that row's `chat_label` is `工程群`

#### Scenario: List-all omits chat_label for global or unmatched rows

- **GIVEN** a global memory and a memory scoped to chat id `D` that has no `chat_allowed` entry
- **WHEN** list-all runs
- **THEN** both rows' `chat_label` is `None`


<!-- @trace
source: chat-allowed-label
updated: 2026-08-27
code:
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - config.example.yaml
  - src/db/schema.sql
  - src/db/settings.rs
  - src/settings/page.html
  - src/config.rs
-->

---
### Requirement: Successful update notifies a live main-chat session when present

When a memory entry's content is successfully updated via MCP `memory_update` or `/remember update`, the system SHALL silently prompt live main-chat sessions (per the operator home classification) with a short notice that includes the new memory content, scoped as follows: if the updated entry is global, every currently live main-chat session SHALL be notified; if the updated entry is thread-scoped, only the live main-chat session whose `chat_id`/`message_thread_id` exactly match the entry's SHALL be notified, and no other session SHALL be notified. The system SHALL NOT notify non-main-chat sessions as part of this path. Desktop-only updates outside these two surfaces are not required to emit this notify by this requirement.

#### Scenario: Global update notifies every live main chat

- **GIVEN** live main-chat sessions for `(C1, None)` and `(C2, None)`
- **WHEN** a global memory is updated via `/remember update`
- **THEN** both sessions receive a silent prompt naming the new memory content

#### Scenario: Thread-scoped update notifies only the matching session

- **GIVEN** live main-chat sessions for `(C1, None)` and `(C2, None)`
- **WHEN** a memory scoped to chat `C1` thread `None` is updated via `memory_update` or `/remember update`
- **THEN** only the `(C1, None)` session receives a silent prompt naming the new memory content
- **AND** the `(C2, None)` session does not receive it

#### Scenario: Live topic is not notified on update

- **WHEN** a memory is updated while only a non-main-chat session is live
- **THEN** that session does not receive the memory-updated notify prompt

<!-- @trace
source: mcp-memory-update
updated: 2026-08-17
code:
  - README.md
  - src/commands.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/main.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/brain.rs
-->