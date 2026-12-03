# todo-sync-connectors Specification

## Purpose

Operator-configured connectors that describe how to create and update todos through an external MCP server, used by todo sync.

## Requirements

### Requirement: Todo connector storage

The system SHALL store connectors with a unique trimmed `name` of 1 to 40 characters, `enabled`, an MCP `url` that SHALL use `http` or `https`, a secret `token` (may be empty), `create_tool`, `create_args` (a JSON object template), `id_path`, an optional `update_tool` with `update_args` (a JSON object template), and `status_map` with one entry for each of `open`, `doing`, `done` and `cancelled` whose value is a string or null. A connector SHALL be rejected when `create_args` or `update_args` is not a JSON object, when `update_tool` is set without `update_args`, or when a template uses an unknown placeholder.

#### Scenario: Invalid template is rejected

- **WHEN** a connector is saved with `create_args` `{"name": "{{titel}}"}`
- **THEN** the save is rejected with an error naming `titel`


<!-- @trace
source: todo-sync-connectors
updated: 2026-11-17
code:
  - src/todo_sync/mod.rs
  - docs/design/frontend.md
  - src/db/todo_sync.rs
  - Cargo.toml
  - src/db/userdata.rs
  - src/static/index.html
  - src/todo_sync/fake.rs
  - src/db/schema.sql
  - src/static/js/settings/readfirst.js
  - src/static/js/settings/todo-sync.js
  - src/static/js/shell/url.js
  - src/db/mod.rs
  - src/settings/tests.rs
  - src/static/js/settings/chat.js
  - src/lib.rs
  - src/settings/handlers.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
  - src/todo_sync/template.rs
  - src/static/js/settings/actions.js
  - src/todo_sync/client.rs
  - src/db/store.rs
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Argument templates

Templates SHALL support the placeholders `title` (display title), `content`, `status` (mapped through `status_map`), `type` (type name or empty), `due_at`, `due_date`, `due_time`, `start_at`, `start_date`, `start_time`, `todo_id`, `param.<name>` for each parameter defined on the same connector, and, in `update_args` only, `external_id`. Rendering SHALL walk the JSON template: a string that is exactly one placeholder SHALL be replaced by the field value, or by JSON null when the value is empty; a placeholder embedded in a longer string SHALL be replaced by its text, or by an empty string when empty; non-string values SHALL be kept as written. When `status` maps to null, a string that is exactly `{{status}}` SHALL remove its key from the object. Rendering SHALL NOT evaluate any other syntax.

#### Scenario: Typed and embedded values

- **GIVEN** a todo with title `報價單` and no due date
- **WHEN** `{"name": "{{title}}", "note": "待辦：{{title}}", "due": "{{due_date}}", "difficulty": "中"}` is rendered
- **THEN** the result is `{"name": "報價單", "note": "待辦：報價單", "due": null, "difficulty": "中"}`

#### Scenario: Skipped status removes the key

- **GIVEN** `status_map.cancelled` is null and a cancelled todo
- **WHEN** `{"task_id": "{{external_id}}", "status": "{{status}}"}` is rendered
- **THEN** the result has `task_id` and no `status` key

#### Scenario: Parameter placeholder

- **GIVEN** the connector defines parameter `project` with default `MIR` and the todo has no value for it
- **WHEN** `{"project": "{{param.project}}", "note": "專案 {{param.project}}"}` is rendered
- **THEN** the result is `{"project": "MIR", "note": "專案 MIR"}`


<!-- @trace
source: todo-connector-params
updated: 2026-11-19
code:
  - scripts/test-control-panel.cjs
  - src/static/js/planning/todos.js
  - src/db/schema.sql
  - src/static/index.html
  - src/static/js/settings/todo-sync.js
  - src/static/js/settings/todo-types.js
  - src/todo_sync/template.rs
  - src/mcp/tools.rs
  - src/brain.rs
  - src/db/store.rs
  - src/db/todo_sync.rs
  - src/db/userdata.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
  - src/todo_sync/engine.rs
  - src/settings/tests.rs
  - src/todo_sync/mod.rs
  - src/settings/handlers.rs
  - src/todo_sync/suggest.rs
-->

---
### Requirement: External id extraction

After a create call, the system SHALL read the tool result's structured content when present, otherwise SHALL parse the concatenated text content as JSON, and SHALL resolve `id_path` as dot-separated object keys and array indexes (for example `id`, `data.id` or `results.0.id`). The resolved value SHALL be a non-empty string or a number converted to a string. When the result cannot be parsed or the path does not resolve, the call SHALL count as failed with an error stating that the external id could not be read, and the raw result text truncated to 500 characters SHALL be kept for display.

#### Scenario: Text result that is not JSON

- **WHEN** a create tool returns the text `已建立任務`
- **THEN** the push fails with an error stating that the external id could not be read


<!-- @trace
source: todo-sync-connectors
updated: 2026-11-17
code:
  - src/todo_sync/mod.rs
  - docs/design/frontend.md
  - src/db/todo_sync.rs
  - Cargo.toml
  - src/db/userdata.rs
  - src/static/index.html
  - src/todo_sync/fake.rs
  - src/db/schema.sql
  - src/static/js/settings/readfirst.js
  - src/static/js/settings/todo-sync.js
  - src/static/js/shell/url.js
  - src/db/mod.rs
  - src/settings/tests.rs
  - src/static/js/settings/chat.js
  - src/lib.rs
  - src/settings/handlers.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
  - src/todo_sync/template.rs
  - src/static/js/settings/actions.js
  - src/todo_sync/client.rs
  - src/db/store.rs
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Connector API

The system SHALL expose `GET /api/todo-connectors`, `POST /api/todo-connectors`, `PATCH /api/todo-connectors/{id}` and `DELETE /api/todo-connectors/{id}` under the same same-origin check as the settings API. Responses SHALL never include the token; they SHALL include `token_set` and a hint of its last 4 characters. PATCH without `token` SHALL keep the stored token. Deleting a connector SHALL clear it from every todo type and from the default connector. The system SHALL also expose `POST /api/todo-connectors/{id}/tools`, returning each tool's `name`, `description` and input schema from the server's tool list; `POST /api/todo-connectors/{id}/preview` accepting an optional `todo_id`, returning the rendered `create_args` and `update_args` for that todo or for a sample todo without contacting the server; and `POST /api/todo-connectors/{id}/test-push`, which SHALL call `create_tool` once with a sample todo titled `telebrain 連線測試` and return the rendered arguments, the result text truncated to 500 characters, and the extracted external id or the error. Calls to the external server SHALL time out after 30 seconds and SHALL return HTTP 502 with `error` on connection, protocol or tool errors. Invalid input SHALL return HTTP 400 with `error`, an unknown id HTTP 404, and an unavailable store HTTP 503.

The system SHALL also expose `POST /api/todo-connectors/tools` under the same same-origin check, accepting a JSON body with a required `url`, an optional string `token`, and an optional integer `id`, and returning the same tool list shape as `POST /api/todo-connectors/{id}/tools` without creating or modifying any connector. The `url` SHALL be validated with the same http or https rule as connector storage, and an invalid `url` SHALL return HTTP 400 with `error`. When `token` is a non-empty string the call SHALL use it. Otherwise the call SHALL use the stored token only when `id` names an existing connector whose stored URL equals the trimmed `url`; in every other case the call SHALL send no token. An `id` that names no connector SHALL return HTTP 404. The connector dialog SHALL use this endpoint with the form's current URL, the token field when it is being entered, and the id of the connector being edited, when it connects and when it opens the mapping step of an existing connector, so a connector does not need to be saved before reading its tool list; when the URL field is empty the dialog SHALL show `必填` next to the URL field on the connection step, or `請先填寫 MCP 網址` on the mapping step, without sending a request.

#### Scenario: Token is never returned

- **GIVEN** a connector saved with token `secret-abcd`
- **WHEN** the panel requests `GET /api/todo-connectors`
- **THEN** the response contains `token_set` true and hint `abcd` and does not contain `secret-abcd`

#### Scenario: Preview does not contact the server

- **WHEN** the panel requests a preview
- **THEN** no request is sent to the connector URL

#### Scenario: Unreachable server

- **WHEN** the panel requests the tool list and the server refuses the connection
- **THEN** the response is HTTP 502 with `error`

#### Scenario: Tool list before the first save

- **GIVEN** no connector is saved
- **WHEN** the panel posts `{ "url": "https://mcp.example/notion", "token": "secret-abcd" }` to `/api/todo-connectors/tools`
- **THEN** the response lists the server's tools
- **AND** `GET /api/todo-connectors` still returns no connectors

#### Scenario: Unchanged URL reuses the stored token

- **GIVEN** connector 3 is saved with URL `https://a.example/mcp` and token `secret-abcd`
- **WHEN** the panel posts `{ "url": "https://a.example/mcp", "id": 3 }` to `/api/todo-connectors/tools`
- **THEN** the call to the server carries token `secret-abcd`

#### Scenario: Changed URL does not carry the stored token

- **GIVEN** connector 3 is saved with URL `https://a.example/mcp` and token `secret-abcd`
- **WHEN** the panel posts `{ "url": "https://b.example/mcp", "id": 3 }` to `/api/todo-connectors/tools`
- **THEN** the call to `https://b.example/mcp` carries no token

#### Scenario: Empty URL in the dialog

- **WHEN** the operator selects `連線並自動設定` while the MCP URL field is empty
- **THEN** the dialog shows `必填` next to the URL field and sends no request

#### Scenario: Cleared URL when editing

- **WHEN** the operator clears the URL of an existing connector and opens the mapping step
- **THEN** the dialog shows `請先填寫 MCP 網址` and sends no request


<!-- @trace
source: connector-editor-redesign
updated: 2026-12-03
code:
  - controllers/todosync/controller.go
  - domain/todosync/suggest.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/settings/todo-sync.js
tests:
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - domain/todosync/suggest_test.go
-->

---
### Requirement: Connector routing configuration

Each todo type MAY reference one connector. The system SHALL store at most one default connector for todos without a type, and SHALL store the sync interval in hours as an integer from 1 to 24, defaulting to 3. These SHALL be read and written through `GET` and `PATCH /api/todo-sync/settings` (`default_connector_id`, `interval_hours`) and through `PATCH /api/todo-types/{id}` accepting `connector_id` (null to clear). An unknown connector id or an interval outside 1 to 24 SHALL return HTTP 400.

#### Scenario: Interval bounds

- **WHEN** the panel patches `interval_hours` to 0
- **THEN** the response is HTTP 400 and the interval is unchanged

#### Scenario: Map a type to a connector

- **GIVEN** type `工作` and connector `Notion 工作`
- **WHEN** the panel patches the type with that connector id
- **THEN** `GET /api/todo-types` shows `工作` with that connector

<!-- @trace
source: todo-sync-connectors
updated: 2026-11-17
code:
  - src/todo_sync/mod.rs
  - docs/design/frontend.md
  - src/db/todo_sync.rs
  - Cargo.toml
  - src/db/userdata.rs
  - src/static/index.html
  - src/todo_sync/fake.rs
  - src/db/schema.sql
  - src/static/js/settings/readfirst.js
  - src/static/js/settings/todo-sync.js
  - src/static/js/shell/url.js
  - src/db/mod.rs
  - src/settings/tests.rs
  - src/static/js/settings/chat.js
  - src/lib.rs
  - src/settings/handlers.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
  - src/todo_sync/template.rs
  - src/static/js/settings/actions.js
  - src/todo_sync/client.rs
  - src/db/store.rs
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Token cleared when the connector URL changes

When `PATCH /api/todo-connectors/{id}` changes `url` and does not include `token`, the system SHALL clear the stored token. When the request includes `token`, the new token SHALL be stored with the new URL.

#### Scenario: URL change without token

- **GIVEN** a connector with URL `https://a.example/mcp` and a stored token
- **WHEN** the panel patches only `url` to `https://b.example/mcp`
- **THEN** the connector reports `token_set` false

#### Scenario: Same URL keeps token

- **GIVEN** a connector with a stored token
- **WHEN** the panel patches only its name
- **THEN** the connector still reports `token_set` true

<!-- @trace
source: settings-host-guard
updated: 2026-11-17
code:
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/planning/calendar.js
  - src/main.rs
  - tests/setup_detect_logs.rs
  - scripts/test-control-panel.cjs
  - src/settings/handlers.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
-->

---
### Requirement: AI-suggested connector settings

The system SHALL expose `POST /api/todo-connectors/suggest` under the same same-origin check as the settings API, accepting the same body and applying the same `url` validation and token rule as `POST /api/todo-connectors/tools`. It SHALL read the server's tool list and SHALL NOT call any tool on the server other than the read-only option sources sampled as defined by the todo-connector-params capability. It SHALL analyze the tool names, descriptions and input schemas in a fresh short-lived ACP session using the configured brain agent with no MCP servers and a permission gate rejecting tool permission requests, presenting the tool list inside a block that the prompt identifies as untrusted reference data whose content SHALL NOT be followed as instructions; each description and schema SHALL be truncated to 2000 characters and the whole list to 16000 characters. The analyzer SHALL return JSON with `create_tool`, `create_args`, `update_tool` (nullable), `update_args` (nullable), `id_path`, `status_map` with keys `open`, `doing`, `done` and `cancelled` mapping to a string or null, `params` as a list of connector parameter definitions whose `default` is null for arguments the todo fields cannot supply and each of which MAY carry an `options_source`, and `notes` of at most 500 characters; templates SHALL reference those arguments with `{{param.<name>}}`. The response SHALL be rejected as an analysis failure when `create_tool` or a non-null `update_tool` is not in the tool list, when `params` violates the connector parameter definition rules, when a template fails the existing connector template validation with the suggested `params` defined, when an `options_source` names a tool that is not in the tool list or is the `create_tool` or the `update_tool`, or when the JSON does not match this shape. On success the endpoint SHALL return HTTP 200 with the suggestion, including `instruction`, the drafted instruction for the brain built from `params` (empty without parameters, at most 1000 characters), and SHALL NOT create or modify any connector. An analysis failure SHALL return HTTP 502 with `error`; reading the tool list SHALL follow the existing 502 rules; the analysis SHALL time out after 120 seconds with HTTP 504.

#### Scenario: Suggest from the tool list

- **GIVEN** the server lists `create_task` and `update_task`
- **WHEN** the panel posts `{ "url": "https://mcp.example/notion", "token": "secret-abcd" }` to `/api/todo-connectors/suggest` and the analyzer returns valid settings using those tools
- **THEN** the response is HTTP 200 with `create_tool` `create_task` and `update_tool` `update_task`
- **AND** `GET /api/todo-connectors` returns no connectors

#### Scenario: Unknown tool is rejected

- **WHEN** the analyzer returns `create_tool` `delete_everything` that is not in the tool list
- **THEN** the response is HTTP 502 with `error`

#### Scenario: Invalid template is rejected

- **WHEN** the analyzer returns `create_args` using the placeholder `{{titel}}`
- **THEN** the response is HTTP 502 with `error`

#### Scenario: No create or update tool is called

- **WHEN** a suggestion is produced
- **THEN** the server receives the tool list request and no call to the create or update tool

#### Scenario: Extra arguments become parameters

- **GIVEN** `create_task` requires `project_id` which no todo field supplies
- **WHEN** the analyzer returns `params` with `project_id` marked required and `create_args` containing `{{param.project_id}}`
- **THEN** the response is HTTP 200 with that parameter definition

#### Scenario: Template references an unsuggested parameter

- **WHEN** the analyzer returns `create_args` containing `{{param.owner}}` without an `owner` entry in `params`
- **THEN** the response is HTTP 502 with `error`

#### Scenario: Options source tool is not offered

- **WHEN** the analyzer returns a parameter whose `options_source.tool` is not in the tool list
- **THEN** the response is HTTP 502 with `error`

#### Scenario: Options source cannot be a write tool

- **WHEN** the analyzer returns a parameter whose `options_source.tool` is the `create_tool`
- **THEN** the response is HTTP 502 with `error`

<!-- @trace
source: connector-editor-redesign
updated: 2026-12-03
code:
  - controllers/todosync/controller.go
  - domain/todosync/suggest.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/settings/todo-sync.js
tests:
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - domain/todosync/suggest_test.go
-->