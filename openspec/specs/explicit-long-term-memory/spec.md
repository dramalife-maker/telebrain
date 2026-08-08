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

- `/remember add <text>` — insert one memory with non-empty trimmed text
- `/remember list` — list current memories with their ids and content
- `/remember remove <id>` — delete the memory with that id

The `/help` and `/start` help text SHALL mention `/remember`. Invalid usage SHALL return a usage error without changing the table.

#### Scenario: Add list and remove via slash

- **WHEN** the admin user sends `/remember add 回覆要短`
- **THEN** a new `memories` row is created with that content
- **AND** the user receives a confirmation that includes the new id

#### Scenario: List shows ids

- **WHEN** memories exist and the admin user sends `/remember list`
- **THEN** the reply includes each memory's id and content

#### Scenario: Remove by id

- **WHEN** the admin user sends `/remember remove <id>` for an existing id
- **THEN** that row is deleted
- **AND** the user receives a confirmation

#### Scenario: Unknown id is rejected

- **WHEN** the admin user sends `/remember remove` with an id that does not exist
- **THEN** the system replies with an error
- **AND** no row is deleted

#### Scenario: /remember is not forwarded to the brain

- **WHEN** the admin user sends `/remember list`
- **THEN** the command path handles it and the brain session is not prompted with that message as user chat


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
### Requirement: Brain can manage memories via MCP tools

The telebrain MCP server SHALL expose `memory_add`, `memory_list`, and `memory_remove` tools with the same durable store as `/remember`. Those tool names SHALL be included in the brain tool allowlist and permission-title generation used for the resident brain. The main-chat briefing SHALL tell the brain to use these tools for durable preferences and constraints, and SHALL distinguish them from short-lived session context.

#### Scenario: memory_add persists a row

- **WHEN** the brain calls `memory_add` with non-empty content
- **THEN** a `memories` row is inserted with that content
- **AND** the tool result identifies the new id

#### Scenario: memory_list returns current entries

- **WHEN** the brain calls `memory_list`
- **THEN** the tool result includes each entry's id and content

#### Scenario: memory_remove deletes by id

- **WHEN** the brain calls `memory_remove` with an existing id
- **THEN** that row is deleted

#### Scenario: Allowlisted permission titles include memory tools

- **WHEN** the brain permission gate evaluates an allowlisted title for `memory_add`
- **THEN** the gate allows that ask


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
### Requirement: New main-chat sessions receive the memory list after briefing

When telebrain opens a **new** underlying ACP session for the main chat (`thread_id` absent / NULL) and at least one memory row exists, the system SHALL send one silent prompt turn containing the current memory list after the main-chat briefing (and after project/thread system prompts when those apply). When the memory list is empty, the system SHALL NOT send that extra turn. Task-topic new sessions SHALL NOT receive this memory injection. Successful resume (`is_new` false) SHALL NOT reinject the memory list solely because memories exist.

#### Scenario: Non-empty memories are injected on new main-chat session

- **WHEN** a new underlying ACP session is opened for the main chat
- **AND** at least one memory row exists
- **THEN** after briefing, telebrain prompts that session with a listing of current memories
- **AND** that turn is not shown to the user as a normal chat reply

#### Scenario: Empty memories skip injection

- **WHEN** a new underlying ACP session is opened for the main chat
- **AND** no memory rows exist
- **THEN** telebrain does not send a memory-list injection turn

#### Scenario: Task topics skip memory injection

- **WHEN** a new underlying ACP session is opened for a non-empty `thread_id`
- **THEN** telebrain does not send the long-term memory list injection for that session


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
### Requirement: Memory writes enforce size limits

The system SHALL reject `memory_add` and `/remember add` when trimmed content is empty, when content exceeds the implemented maximum character length, or when the number of existing rows is already at the implemented maximum count. On rejection, no new row is inserted.

#### Scenario: Over-limit add is rejected

- **WHEN** the memory table is already at the maximum entry count
- **AND** the user or brain attempts to add another memory
- **THEN** the operation fails with an error result
- **AND** the table row count is unchanged

##### Example: guardrails

| input | result |
| ----- | ------ |
| empty / whitespace-only content | rejected |
| content longer than max chars | rejected |
| add when at max count | rejected |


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
### Requirement: Successful add notifies a live main-chat session when present

After a successful `memory_add` or `/remember add`, if a live in-memory main-chat session exists, the system SHALL attempt one silent prompt informing that session of the newly added memory content. Failure of that live notify SHALL NOT roll back the durable insert. Removals SHALL NOT require replaying the full memory list into the live session.

#### Scenario: Live main-chat session is notified on add

- **WHEN** a memory is successfully added
- **AND** a live main-chat session slot exists
- **THEN** telebrain prompts that live session with the new memory content
- **AND** that notify turn is not shown as a user-facing chat message from the command/MCP path beyond the slash confirmation itself

#### Scenario: Live notify failure keeps the row

- **WHEN** durable insert succeeds
- **AND** the live notify prompt fails
- **THEN** the `memories` row remains stored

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