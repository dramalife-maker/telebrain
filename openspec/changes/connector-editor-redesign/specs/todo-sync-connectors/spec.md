## MODIFIED Requirements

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
