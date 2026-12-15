# inbox-candidate-title Specification

## Purpose

Inbox candidates carry a short AI title so the digest confirm list and todos added from candidates say what is to be done, with a clean fallback instead of the `[inbox]` header line.

## Requirements

### Requirement: Classifier gives a title for tasks

When the digest classifier judges a message to be a task it SHALL also return a short title, which the system SHALL normalize (control characters and newlines to spaces, trimmed, at most 40 characters, blank as none) and store with the candidate in the same transaction. A missing or unreadable title SHALL leave the candidate without a title and SHALL NOT fail the digest.

#### Scenario: Task gets a title

- **WHEN** the classifier answers `yes` with title `確認明天會議改 3 點`
- **THEN** the stored candidate has that title

#### Scenario: Bad title does not fail the digest

- **WHEN** the classifier answers `yes` with a 100-character, multi-line title
- **THEN** the digest succeeds and the candidate title is the first 40 characters with newlines replaced by spaces

#### Scenario: Missing title is tolerated

- **WHEN** the classifier answers `yes` without a title
- **THEN** the candidate is stored without a title and the digest succeeds


<!-- @trace
source: inbox-candidate-title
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
  - cmd/rdbms/migrate/files/1797500000_add_inbox_candidate_title.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/models/inbox_candidate.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_sync.go
  - database/repository/inbox_candidate.go
  - database/repository/todo.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_sync.go
  - domain/inbox/advice_todo.go
  - domain/inbox/candidate.go
  - domain/inbox/confirm.go
  - domain/todo/repository.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice_close.go
  - services/inbox/classifier.go
  - services/inbox/digest.go
  - services/inbox/sink.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
tests:
  - cmd/rdbms/migrate/advice_todo_sync_columns_test.go
  - cmd/rdbms/migrate/inbox_candidate_title_test.go
  - controllers/inbox/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_candidate_title_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_content_test.go
  - domain/inbox/advice_todo_test.go
  - domain/inbox/candidate_title_test.go
  - domain/inbox/confirm_test.go
  - routers/miniapp_test.go
  - routers/todo_routes_test.go
  - services/events/tables_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_todo_resume_test.go
  - services/inbox/advice_todo_sync_test.go
  - services/inbox/candidate_todo_title_test.go
  - services/inbox/classifier_test.go
  - services/inbox/digest_test.go
  - services/inbox/run_kind_test.go
  - services/inbox/sink_test.go
-->

---
### Requirement: Confirm list shows the title

The Telegram confirm list entry SHALL be `[chat] sender: title` when the candidate has a title, the title taking the place of the message snippet, and its existing label otherwise.

#### Scenario: Entry shows title

- **WHEN** a candidate with title `確認明天會議改 3 點` from sender `小美` in chat `設計群` is listed
- **THEN** its entry shows `[設計群] 小美: 確認明天會議改 3 點`, without the message snippet


<!-- @trace
source: inbox-candidate-title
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
  - cmd/rdbms/migrate/files/1797500000_add_inbox_candidate_title.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/models/inbox_candidate.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_sync.go
  - database/repository/inbox_candidate.go
  - database/repository/todo.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_sync.go
  - domain/inbox/advice_todo.go
  - domain/inbox/candidate.go
  - domain/inbox/confirm.go
  - domain/todo/repository.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice_close.go
  - services/inbox/classifier.go
  - services/inbox/digest.go
  - services/inbox/sink.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
tests:
  - cmd/rdbms/migrate/advice_todo_sync_columns_test.go
  - cmd/rdbms/migrate/inbox_candidate_title_test.go
  - controllers/inbox/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_candidate_title_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_content_test.go
  - domain/inbox/advice_todo_test.go
  - domain/inbox/candidate_title_test.go
  - domain/inbox/confirm_test.go
  - routers/miniapp_test.go
  - routers/todo_routes_test.go
  - services/events/tables_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_todo_resume_test.go
  - services/inbox/advice_todo_sync_test.go
  - services/inbox/candidate_todo_title_test.go
  - services/inbox/classifier_test.go
  - services/inbox/digest_test.go
  - services/inbox/run_kind_test.go
  - services/inbox/sink_test.go
-->

---
### Requirement: Todos from candidates use the title or a clean fallback

Adding a candidate to the todos from Telegram or the console SHALL title the todo with the candidate title; without one it SHALL use `<chat title> 的訊息`, or `收件匣訊息` when the chat title is missing. An advice added to the todos without an AI title SHALL use the same fallback. No todo title SHALL start with `[inbox]`. The todo content SHALL keep its existing format.

#### Scenario: Candidate with title

- **WHEN** the owner adds a candidate titled `確認明天會議改 3 點` from chat `設計群`
- **THEN** the todo title is `確認明天會議改 3 點`

#### Scenario: Candidate without title

- **WHEN** the owner adds a candidate without a title from chat `設計群`
- **THEN** the todo title is `設計群 的訊息`

#### Scenario: No chat title either

- **WHEN** the candidate has neither a title nor a chat title
- **THEN** the todo title is `收件匣訊息`

<!-- @trace
source: inbox-candidate-title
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
  - cmd/rdbms/migrate/files/1797500000_add_inbox_candidate_title.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/models/inbox_candidate.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_sync.go
  - database/repository/inbox_candidate.go
  - database/repository/todo.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_sync.go
  - domain/inbox/advice_todo.go
  - domain/inbox/candidate.go
  - domain/inbox/confirm.go
  - domain/todo/repository.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice_close.go
  - services/inbox/classifier.go
  - services/inbox/digest.go
  - services/inbox/sink.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
tests:
  - cmd/rdbms/migrate/advice_todo_sync_columns_test.go
  - cmd/rdbms/migrate/inbox_candidate_title_test.go
  - controllers/inbox/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/heartbeat_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_candidate_title_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_content_test.go
  - domain/inbox/advice_todo_test.go
  - domain/inbox/candidate_title_test.go
  - domain/inbox/confirm_test.go
  - routers/miniapp_test.go
  - routers/todo_routes_test.go
  - services/events/tables_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_todo_resume_test.go
  - services/inbox/advice_todo_sync_test.go
  - services/inbox/candidate_todo_title_test.go
  - services/inbox/classifier_test.go
  - services/inbox/digest_test.go
  - services/inbox/run_kind_test.go
  - services/inbox/sink_test.go
-->