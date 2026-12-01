# kiro-acp-brain Specification

## Purpose

TBD - created by archiving change 'enable-kiro-brain'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/profiles/kiro.rs`（Kiro profile）、
`src/brain.rs`（`switch_agent`、MCP title 白名單）、`src/config.rs`（`brain.agent`
設成 `kiro`）、`src/mcp/tools.rs`（個人待辦工具維持 `mytodo_*` 前綴）。文件說明見
根目錄 `README.md`「加 Kiro CLI 當 worker／大腦」一節。

## Requirements

### Requirement: Personal todo MCP tools use the mytodo prefix

Telebrain SHALL expose personal-todo MCP tools under the names `mytodo_add`, `mytodo_list`, `mytodo_update`, `mytodo_start`, `mytodo_complete`, and `mytodo_cancel`. `mytodo_add` SHALL accept `title` and optional `content`, `type` (a todo type name), `start_at`, `due_at`, `chat_id`, `thread_id` and `advice_id`. `mytodo_update` SHALL accept `todo_id` and optional `title`, `content`, `type`, `start_at` and `due_at`; an omitted field SHALL stay unchanged and an empty string SHALL clear `content`, `type`, `start_at` or `due_at`, while a blank `title` SHALL be rejected. A `type` that matches no configured type name after trimming SHALL be rejected with a message listing the configured names, or stating that no types are configured. Dates and the start-before-due rule SHALL follow the todo record requirements, and rejections SHALL return a message starting with `錯誤：` without changing the todo. `mytodo_list` SHALL list todos with status `open` and `doing` by default and each row SHALL show its id, status, display title, type when set, start when set, and due when set. `mytodo_start` SHALL set a todo to `doing`. It SHALL NOT register MCP tools named `todo_add`, `todo_list`, `todo_complete`, or `todo_cancel`. Brain briefing text and permission allowlists SHALL use the `mytodo_*` names.

#### Scenario: MCP tool list uses mytodo names only

- **WHEN** a client lists tools on the telebrain MCP server
- **THEN** the list SHALL include `mytodo_list` and `mytodo_update` and SHALL NOT include `todo_list`

#### Scenario: Legacy todo tool names are absent

- **WHEN** a client attempts to call `todo_add` on the telebrain MCP server
- **THEN** the server SHALL not expose that tool name

#### Scenario: Started todo stays in the default list

- **WHEN** a client calls `mytodo_start` for a todo and then `mytodo_list` without a status
- **THEN** the list includes that todo marked `doing`

#### Scenario: Update moves the due date

- **GIVEN** todo 7 with due date `2026-11-18`
- **WHEN** a client calls `mytodo_update` with `todo_id` 7 and `due_at` `2026-11-25`
- **THEN** todo 7 has due date `2026-11-25` and its title and status are unchanged

#### Scenario: Unknown type lists the configured names

- **GIVEN** configured types `工作` and `生活`
- **WHEN** a client calls `mytodo_add` with type `公事`
- **THEN** the result starts with `錯誤：`, names `工作` and `生活`, and no todo is created

#### Scenario: Chat source from the brain

- **WHEN** a client calls `mytodo_add` with title `回覆報價`, `chat_id` `-100` and `thread_id` `42`
- **THEN** the new todo has `source_type` `chat` with `chat_id` -100 and `thread_id` `42`


<!-- @trace
source: todo-fields
updated: 2026-11-17
code:
  - src/db/store.rs
  - src/brain.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/inbox/sink.rs
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/db/schema.sql
-->

---
