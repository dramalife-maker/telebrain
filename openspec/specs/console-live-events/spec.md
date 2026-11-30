# console-live-events Specification

## Purpose

Pushes change notifications from the backend to the control console so every screen refreshes as soon as its data changes, replacing fixed-interval polling while keeping a slow fallback when the push connection is lost.

## Requirements

### Requirement: Server-sent change events

The settings API SHALL expose `GET /api/events` as a Server-Sent Events stream under the same same-origin check as the settings API. On connect it SHALL send an event named `hello`; it SHALL send a comment line at least every 25 seconds; each change notification SHALL be an event whose name is a topic and whose data is `{}`. Topics SHALL be `todos`, `todo-sync`, `schedules`, `inbox`, `advice-thread`, `memory`, `projects`, `sessions`, `settings`, `status`, `brain` and `logs`. At most 16 streams SHALL be open at once and a further request SHALL return HTTP 503. When a subscriber falls behind and notifications were dropped, the stream SHALL send an event named `resync`.

#### Scenario: Stream starts with hello

- **WHEN** the console opens `GET /api/events`
- **THEN** the response has content type `text/event-stream` and the first event is `hello`

#### Scenario: Foreign host is rejected

- **WHEN** `GET /api/events` arrives with a Host header that fails the same-origin check
- **THEN** the request is rejected like other settings API requests

#### Scenario: Connection limit

- **GIVEN** 16 event streams are open
- **WHEN** another `GET /api/events` arrives
- **THEN** the response is HTTP 503


<!-- @trace
source: console-live-events
updated: 2026-11-19
code:
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/db/store.rs
  - src/main.rs
  - src/settings/events.rs
  - src/settings/handlers.rs
  - src/settings/mod.rs
  - src/settings/non_db.rs
  - src/settings/state.rs
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/app.js
  - src/static/js/core/events.js
  - src/static/js/core/state.js
  - src/static/js/schedule/list.js
  - src/static/js/settings/chat.js
  - src/static/js/shell/status.js
  - tests/setup_detect_logs.rs
-->

---
### Requirement: Change detection for every writer

Every connection of the main database pool SHALL report row changes so that a change to a table SHALL emit its topic regardless of which component wrote it: `todos` and `todo_types` emit `todos`; `todo_connectors`, `todo_sync_settings`, `todo_sync_links` and `todo_sync_runs` emit `todo-sync`; `schedules` and `followups` emit `schedules`; `inbox_candidates`, `inbox_advice_batches` and `inbox_advice_inputs` emit `inbox`; `inbox_advice_messages` and `inbox_advice_batches` emit `advice-thread`; `memories` emits `memory`; `projects` and `project_proposals` emit `projects`; `sessions` emits `sessions`; `app_settings`, `agents`, `agent_models`, `chat_allowed` and `inbox_whitelist` emit `settings`. Other tables SHALL NOT emit events. Repeated changes to the same topic within 200 milliseconds SHALL be sent as one event. The change callback SHALL NOT perform I/O or block. The backend SHALL also check once per second, only while at least one stream is open, whether the runtime status snapshot, the `GET /api/brain` response, or the newest log file's size or modification time changed, and SHALL emit `status`, `brain` or `logs` respectively when it did.

#### Scenario: Brain adds a todo

- **GIVEN** the console has an open event stream
- **WHEN** the brain creates a todo through `mytodo_add`
- **THEN** the stream receives one `todos` event

#### Scenario: Bursts are merged

- **WHEN** five todos are updated within 200 milliseconds
- **THEN** the stream receives exactly one `todos` event for that burst

#### Scenario: Audit writes are silent

- **WHEN** only `audit_log` is written
- **THEN** no event is sent

#### Scenario: Runtime status change

- **WHEN** the runtime status snapshot changes
- **THEN** the stream receives a `status` event within about one second


<!-- @trace
source: console-live-events
updated: 2026-11-19
code:
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/db/store.rs
  - src/main.rs
  - src/settings/events.rs
  - src/settings/handlers.rs
  - src/settings/mod.rs
  - src/settings/non_db.rs
  - src/settings/state.rs
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/app.js
  - src/static/js/core/events.js
  - src/static/js/core/state.js
  - src/static/js/schedule/list.js
  - src/static/js/settings/chat.js
  - src/static/js/shell/status.js
  - tests/setup_detect_logs.rs
-->

---
### Requirement: Console refreshes on events with a polling fallback

The console SHALL open one event stream per page and SHALL NOT poll on a fixed 3-second interval. On an event it SHALL refetch, through the existing APIs, only the visible views that show that topic's data: `status` and `brain` refresh the header; `inbox` refreshes the inbox badge and the inbox list; `advice-thread` refreshes the open advice discussion; `logs` refreshes the log view when it is visible; `todos` refreshes visible todo, calendar and overview views; `schedules` refreshes visible schedule, calendar and overview views; `memory`, `projects` and `sessions` refresh the context views and the overview agent block; `todo-sync` and `settings` refresh the matching settings sections. A refresh SHALL NOT overwrite a form with unsaved edits. On `resync` and after a successful reconnect the console SHALL refresh every registered view once. While the stream is disconnected the console SHALL show `連線中斷，重新連線中…` in the header status and SHALL refresh every registered view every 30 seconds; after reconnecting it SHALL stop that polling and restore the header status.

#### Scenario: Todo appears without reload

- **GIVEN** the overview is visible
- **WHEN** the stream delivers a `todos` event
- **THEN** the overview refetches its todos and shows the new todo

#### Scenario: No fixed-interval polling

- **WHEN** the console has been open for 10 seconds with a connected stream and no events
- **THEN** no request to `/api/status` is repeated on a 3-second interval

#### Scenario: Disconnected fallback

- **WHEN** the event stream fails
- **THEN** the header shows `連線中斷，重新連線中…` and registered views are refreshed every 30 seconds
- **AND** after the stream reconnects every registered view is refreshed once and the 30-second polling stops

#### Scenario: Editing is not overwritten

- **GIVEN** the todo editor dialog has unsaved edits
- **WHEN** a `todos` event arrives
- **THEN** the dialog keeps the typed values

<!-- @trace
source: console-live-events
updated: 2026-11-19
code:
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/db/store.rs
  - src/main.rs
  - src/settings/events.rs
  - src/settings/handlers.rs
  - src/settings/mod.rs
  - src/settings/non_db.rs
  - src/settings/state.rs
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/app.js
  - src/static/js/core/events.js
  - src/static/js/core/state.js
  - src/static/js/schedule/list.js
  - src/static/js/settings/chat.js
  - src/static/js/shell/status.js
  - tests/setup_detect_logs.rs
-->

---
### Requirement: Every console topic has a publisher

Every topic the console subscribes to SHALL be emitted by production code: `inbox`, `advice-thread` and `settings` SHALL be emitted after the writes listed in "Change detection for every writer", whichever component wrote them, and `status`, `brain` and `logs` SHALL be emitted by the once-per-second check while at least one stream is open.

#### Scenario: Brain reply in an advice discussion

- **GIVEN** the console has an open event stream and shows the discussion of advice `#12`
- **WHEN** the brain answer to a discussion message of `#12` is recorded
- **THEN** the stream receives an `advice-thread` event and the panel shows the answer without switching advice

#### Scenario: New advice reaches the inbox list

- **GIVEN** the console has an open event stream
- **WHEN** a new advice batch is saved
- **THEN** the stream receives an `inbox` event

#### Scenario: Settings saved

- **WHEN** the settings are saved
- **THEN** the stream receives a `settings` event

#### Scenario: Log grows

- **GIVEN** a stream is open
- **WHEN** a line is appended to the newest log file
- **THEN** the stream receives a `logs` event within about one second

<!-- @trace
source: go-live-events-missing-topics
updated: 2026-11-30
code:
  - AGENTS.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/brain/controller.go
  - docs/design/architecture.md
  - domain/event/event.go
  - pkg/rdbms/observe.go
  - pkg/rdbms/open.go
  - services/events/hub.go
  - services/events/sources.go
  - services/events/tables.go
  - services/events/watch.go
tests:
  - contract-tests/events_test.go
  - domain/event/publishers_test.go
  - pkg/rdbms/observe_test.go
  - services/events/publish_test.go
  - services/events/sources_test.go
  - services/events/tables_test.go
  - services/events/watch_test.go
-->