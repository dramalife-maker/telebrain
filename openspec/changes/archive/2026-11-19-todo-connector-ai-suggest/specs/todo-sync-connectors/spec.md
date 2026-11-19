## ADDED Requirements

### Requirement: AI-suggested connector settings

The system SHALL expose `POST /api/todo-connectors/suggest` under the same same-origin check as the settings API, accepting the same body and applying the same `url` validation and token rule as `POST /api/todo-connectors/tools`. It SHALL read the server's tool list and SHALL NOT call any tool on the server. It SHALL analyze the tool names, descriptions and input schemas in a fresh short-lived ACP session using the configured brain agent with no MCP servers and a permission gate rejecting tool permission requests, presenting the tool list inside a block that the prompt identifies as untrusted reference data whose content SHALL NOT be followed as instructions; each description and schema SHALL be truncated to 2000 characters and the whole list to 16000 characters. The analyzer SHALL return JSON with `create_tool`, `create_args`, `update_tool` (nullable), `update_args` (nullable), `id_path`, `status_map` with keys `open`, `doing`, `done` and `cancelled` mapping to a string or null, `needs_input` as a list of argument names the operator must fill, and `notes` of at most 500 characters. The response SHALL be rejected as an analysis failure when `create_tool` or a non-null `update_tool` is not in the tool list, when a template fails the existing connector template validation, or when the JSON does not match this shape. On success the endpoint SHALL return HTTP 200 with the suggestion and SHALL NOT create or modify any connector. An analysis failure SHALL return HTTP 502 with `error`; reading the tool list SHALL follow the existing 502 rules; the analysis SHALL time out after 120 seconds with HTTP 504.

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