## MODIFIED Requirements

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

## ADDED Requirements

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
