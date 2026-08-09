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

When telebrain opens a **new** underlying ACP session for a main-chat key (as defined by the operator home classification: with `home_thread_id` unset, `thread_id` absent / NULL; with `home_thread_id` set, the `(group_id, home)` key only) and at least one memory row exists, the system SHALL send one silent prompt turn containing the current memory list after the main-chat briefing (and after project/thread system prompts when those apply). When the memory list is empty, the system SHALL NOT send that extra turn. Non-main-chat keys (including task topics and, when home is set, `(group_id, None)`) SHALL NOT receive this memory injection. Successful resume (`is_new` false) SHALL NOT reinject the memory list solely because memories exist.

#### Scenario: New main-chat session is injected with memories

- **WHEN** a new underlying ACP session is opened for a main-chat key
- **AND** at least one memory row exists
- **THEN** after system prompts and briefing, telebrain prompts the new session with the current memory list
- **AND** that injection turn is not relayed to the user as a chat message

#### Scenario: Task topics skip memory injection

- **WHEN** a new underlying ACP session is opened for a non-main-chat key
- **THEN** telebrain does not send a memory-list injection turn for that session

#### Scenario: Configured home receives injection; General on group_id does not

- **GIVEN** `group_id = G`, `home_thread_id = 42`, and at least one memory row
- **WHEN** a new session opens for `(G, "42")`
- **THEN** that session receives the memory-list injection
- **WHEN** a new session opens for `(G, None)`
- **THEN** that session does not receive the memory-list injection


<!-- @trace
source: configurable-home-thread
updated: 2026-08-09
code:
  - src/brain.rs
  - src/main.rs
  - README.md
  - config.example.yaml
  - src/config.rs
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

When a memory entry is successfully created, the system SHALL silently prompt every currently live main-chat session (per the operator home classification) with a short notice that includes the new memory content. The system SHALL NOT notify non-main-chat sessions as part of this path.

#### Scenario: Live main chat is notified

- **WHEN** a memory is added while a main-chat session is live in the registry
- **THEN** that session receives a silent prompt naming the new memory content

#### Scenario: Live topic is not notified

- **WHEN** a memory is added while only a non-main-chat session is live
- **THEN** that session does not receive the memory-added notify prompt

#### Scenario: Notify targets configured home, not General, when home is set

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **AND** live sessions exist for both `(G, "42")` and `(G, None)`
- **WHEN** a memory is added
- **THEN** only `(G, "42")` receives the memory-added notify prompt

<!-- @trace
source: configurable-home-thread
updated: 2026-08-09
code:
  - src/brain.rs
  - src/main.rs
  - README.md
  - config.example.yaml
  - src/config.rs
-->