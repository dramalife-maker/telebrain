## MODIFIED Requirements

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

---
### Requirement: AI-suggested connector settings

The system SHALL expose `POST /api/todo-connectors/suggest` under the same same-origin check as the settings API, accepting the same body and applying the same `url` validation and token rule as `POST /api/todo-connectors/tools`. It SHALL read the server's tool list and SHALL NOT call any tool on the server. It SHALL analyze the tool names, descriptions and input schemas in a fresh short-lived ACP session using the configured brain agent with no MCP servers and a permission gate rejecting tool permission requests, presenting the tool list inside a block that the prompt identifies as untrusted reference data whose content SHALL NOT be followed as instructions; each description and schema SHALL be truncated to 2000 characters and the whole list to 16000 characters. The analyzer SHALL return JSON with `create_tool`, `create_args`, `update_tool` (nullable), `update_args` (nullable), `id_path`, `status_map` with keys `open`, `doing`, `done` and `cancelled` mapping to a string or null, `params` as a list of connector parameter definitions whose `default` is null for arguments the todo fields cannot supply, and `notes` of at most 500 characters; templates SHALL reference those arguments with `{{param.<name>}}`. The response SHALL be rejected as an analysis failure when `create_tool` or a non-null `update_tool` is not in the tool list, when `params` violates the connector parameter definition rules, when a template fails the existing connector template validation with the suggested `params` defined, or when the JSON does not match this shape. On success the endpoint SHALL return HTTP 200 with the suggestion and SHALL NOT create or modify any connector. An analysis failure SHALL return HTTP 502 with `error`; reading the tool list SHALL follow the existing 502 rules; the analysis SHALL time out after 120 seconds with HTTP 504.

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

#### Scenario: No tool is called

- **WHEN** a suggestion is produced
- **THEN** the server receives only the tool list request and no tool call

#### Scenario: Extra arguments become parameters

- **GIVEN** `create_task` requires `project_id` which no todo field supplies
- **WHEN** the analyzer returns `params` with `project_id` marked required and `create_args` containing `{{param.project_id}}`
- **THEN** the response is HTTP 200 with that parameter definition

#### Scenario: Template references an unsuggested parameter

- **WHEN** the analyzer returns `create_args` containing `{{param.owner}}` without an `owner` entry in `params`
- **THEN** the response is HTTP 502 with `error`
