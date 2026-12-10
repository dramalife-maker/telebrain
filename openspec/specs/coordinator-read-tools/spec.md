# coordinator-read-tools Specification

## Purpose

讓協調者讀得到單一待辦的完整內容與單一收件匣建議的 AI 整理內容，交辦時不必請擁有者複製貼上。

## Requirements

### Requirement: Coordinator can read one todo in full

The MCP tool `mytodo_get` SHALL take a todo id (in any accepted id form) and return that todo's list line, its full content, its params, and the ids of the inbox advice linked to it, omitting empty fields. An unknown id or an id of another type SHALL return an error message and no todo data.

#### Scenario: Todo with content, params and linked advice

- **WHEN** an AI calls `mytodo_get` with `T-56` and todo 56 has content, two params and is linked to advice 17
- **THEN** the reply has the line for `T-56`, the full content, both params and `A-17`

#### Scenario: Unknown todo

- **WHEN** an AI calls `mytodo_get` with an id that does not exist
- **THEN** the reply says the todo was not found


<!-- @trace
source: coordinator-read-tools
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/read_advice.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_todo.go
  - domain/inbox/advice_repository.go
  - services/mcp/advice_tools.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
tests:
  - database/repository/inbox_advice_test.go
  - services/mcp/advice_read_test.go
  - services/mcp/entity_ids_test.go
  - services/mcp/read_tools_test.go
  - services/mcp/server_test.go
  - services/mcp/short_lived_test.go
  - services/mcp/todo_tools_test.go
-->

---
### Requirement: Coordinator can read one inbox advice without source messages

The MCP tool `inbox_advice_get` SHALL take an advice id and return its status, title, source chat and thread names, the AI-written summary, known facts, next steps, open questions and reply draft, and the ids of linked todos, omitting empty fields, and SHALL end with a line saying the content is AI-written and excludes the original messages. It SHALL NOT return the input snapshot, any original message text, sender accounts, image paths or discussion content.

#### Scenario: Advice with AI result

- **WHEN** an AI calls `inbox_advice_get` with `A-17` and advice 17 has an AI result and is linked to todo 56
- **THEN** the reply has `A-17`, its status and title, the summary, facts, next steps, open questions, draft and `T-56`
- **AND** none of the advice's input snapshot text appears

#### Scenario: Advice without AI result

- **WHEN** an AI calls `inbox_advice_get` for a failed advice
- **THEN** the reply has only the first line, the source, linked todos and the closing line


<!-- @trace
source: coordinator-read-tools
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/read_advice.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_todo.go
  - domain/inbox/advice_repository.go
  - services/mcp/advice_tools.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
tests:
  - database/repository/inbox_advice_test.go
  - services/mcp/advice_read_test.go
  - services/mcp/entity_ids_test.go
  - services/mcp/read_tools_test.go
  - services/mcp/server_test.go
  - services/mcp/short_lived_test.go
  - services/mcp/todo_tools_test.go
-->

---
### Requirement: Read tools are offered to the coordinator but not to coworker groups

`mytodo_get` and `inbox_advice_get` SHALL be in the resident tool set and the short-lived read-only tool set, and SHALL NOT be in the coworker group tool set.

#### Scenario: Coworker session cannot read todos

- **WHEN** a coworker group session lists its tools
- **THEN** neither `mytodo_get` nor `inbox_advice_get` is listed

<!-- @trace
source: coordinator-read-tools
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/read_advice.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_todo.go
  - domain/inbox/advice_repository.go
  - services/mcp/advice_tools.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
tests:
  - database/repository/inbox_advice_test.go
  - services/mcp/advice_read_test.go
  - services/mcp/entity_ids_test.go
  - services/mcp/read_tools_test.go
  - services/mcp/server_test.go
  - services/mcp/short_lived_test.go
  - services/mcp/todo_tools_test.go
-->