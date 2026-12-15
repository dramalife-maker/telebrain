# advice-todo-sync Specification

## Purpose

Todos created as a whole from an inbox advice keep up with the advice: their content follows the advice's summary, next step, questions and answers as the advice changes, unless the owner edited the content, while title and status stay the owner's.

## Requirements

### Requirement: Whole-advice todos record their auto-written content

A todo created from an advice by the add-to-todo action or by a re-evaluation SHALL get the content built from the advice (summary, next step, questions with any answers, then `---`, `原始訊息` and the source message), and the system SHALL record that exact content as the todo's last auto-written content in the same transaction as the todo and its link. A todo linked to an advice in any other way (a subtask created in a discussion) SHALL have no record. Todos created before this feature SHALL have no record.

#### Scenario: Re-evaluation todo gets full content

- **WHEN** a re-evaluation of an advice with summary `要報價單`, next step `寄報價` and question `要幾份？` creates a todo
- **THEN** the todo content contains `要報價單`, `寄報價`, `要幾份？` and a `原始訊息` section, and its last auto-written content equals that content

#### Scenario: Subtask has no record

- **WHEN** a discussion adds a todo linked to the advice with its own content
- **THEN** that todo has no last auto-written content


<!-- @trace
source: advice-todo-sync
updated: 2026-12-14
code:
  - CHANGELOG.md
  - application/inbox/command/actions.go
  - application/inbox/command/advice.go
  - application/inbox/command/resume_advice_sync.go
  - application/inbox/query/todo_advice_sync.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797400000_add_advice_todo_sync_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_sync.go
  - database/repository/todo.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_sync.go
  - domain/inbox/advice_todo.go
  - domain/todo/repository.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice_close.go
  - services/inbox/sink.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
tests:
  - cmd/rdbms/migrate/advice_todo_sync_columns_test.go
  - controllers/inbox/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_content_test.go
  - domain/inbox/advice_todo_test.go
  - routers/miniapp_test.go
  - routers/todo_routes_test.go
  - services/events/tables_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_todo_resume_test.go
  - services/inbox/advice_todo_sync_test.go
  - services/inbox/sink_test.go
-->

---
### Requirement: Advice changes update the todo content

When an advice's content changes by a re-evaluation update, an adopted discussion proposal, or a question answer being recorded, the system SHALL, in the same transaction, rewrite each linked todo that has a record, is neither done nor cancelled, and whose content still equals its record, with freshly built content that starts with a line `MM/DD HH:MM 依建議更新` in the owner's timezone and shows each answered question as `- question → answer`; it SHALL store the new content as the record. When the new content, ignoring that first line, equals the record, the todo SHALL NOT be written. The title SHALL NOT change. The due date SHALL be filled only when the todo has none and the advice carries one. No notification SHALL be sent.

#### Scenario: Answered question appears in the todo

- **WHEN** a todo created from an advice with question `要幾份？` is unedited and the answer `30 份` is recorded
- **THEN** the todo content shows `- 要幾份？ → 30 份` under a first line ending in `依建議更新`, and the title is unchanged

#### Scenario: No change means no write

- **WHEN** a re-evaluation update produces the same summary, next step and questions
- **THEN** the todo content and its update time are unchanged

#### Scenario: Closed todo is not touched

- **WHEN** the linked todo is done and the advice is updated
- **THEN** the todo content is unchanged

#### Scenario: Existing due date is kept

- **WHEN** the todo has due date 2026-12-20 and the advice update carries 2026-12-18
- **THEN** the due date stays 2026-12-20


<!-- @trace
source: advice-todo-sync
updated: 2026-12-14
code:
  - CHANGELOG.md
  - application/inbox/command/actions.go
  - application/inbox/command/advice.go
  - application/inbox/command/resume_advice_sync.go
  - application/inbox/query/todo_advice_sync.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797400000_add_advice_todo_sync_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_sync.go
  - database/repository/todo.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_sync.go
  - domain/inbox/advice_todo.go
  - domain/todo/repository.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice_close.go
  - services/inbox/sink.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
tests:
  - cmd/rdbms/migrate/advice_todo_sync_columns_test.go
  - controllers/inbox/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_content_test.go
  - domain/inbox/advice_todo_test.go
  - routers/miniapp_test.go
  - routers/todo_routes_test.go
  - services/events/tables_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_todo_resume_test.go
  - services/inbox/advice_todo_sync_test.go
  - services/inbox/sink_test.go
-->

---
### Requirement: Owner edits stop the sync until resumed

A todo whose content differs from its record SHALL NOT be rewritten by advice changes. The console todo API SHALL report `advice_sync` as `none`, `syncing` or `stopped` for todos linked to an advice. The todo editor SHALL show "你改過內文，已停止自動更新" with a "恢復自動更新" button when stopped, and the button with "這張待辦不會自動更新" when none. Resuming SHALL, after a confirmation, overwrite the content with fresh advice content and record it, and SHALL be refused with 409 for a done or cancelled todo.

#### Scenario: Edited todo is kept

- **WHEN** the owner edits a synced todo's content and the advice is then updated
- **THEN** the todo keeps the owner's content and the API reports `stopped`

#### Scenario: Resume restores sync

- **WHEN** the owner presses 恢復自動更新 on a stopped todo and confirms
- **THEN** the content becomes the advice's latest content, the API reports `syncing`, and the next advice update rewrites it

#### Scenario: Old todo can be brought in

- **WHEN** the owner presses 恢復自動更新 on a todo created before this feature
- **THEN** it is overwritten with the advice's latest content and reports `syncing`

<!-- @trace
source: advice-todo-sync
updated: 2026-12-14
code:
  - CHANGELOG.md
  - application/inbox/command/actions.go
  - application/inbox/command/advice.go
  - application/inbox/command/resume_advice_sync.go
  - application/inbox/query/todo_advice_sync.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797400000_add_advice_todo_sync_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_sync.go
  - database/repository/todo.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_sync.go
  - domain/inbox/advice_todo.go
  - domain/todo/repository.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice_close.go
  - services/inbox/sink.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
tests:
  - cmd/rdbms/migrate/advice_todo_sync_columns_test.go
  - controllers/inbox/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_content_test.go
  - domain/inbox/advice_todo_test.go
  - routers/miniapp_test.go
  - routers/todo_routes_test.go
  - services/events/tables_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_todo_resume_test.go
  - services/inbox/advice_todo_sync_test.go
  - services/inbox/sink_test.go
-->