## MODIFIED Requirements

### Requirement: Connector API

The system SHALL expose `GET /api/todo-connectors`, `POST /api/todo-connectors`, `PATCH /api/todo-connectors/{id}` and `DELETE /api/todo-connectors/{id}` under the same same-origin check as the settings API. Responses SHALL never include the token; they SHALL include `token_set` and a hint of its last 4 characters. PATCH without `token` SHALL keep the stored token. Deleting a connector SHALL clear it from every todo type and from the default connector. The system SHALL also expose `POST /api/todo-connectors/{id}/tools`, returning each tool's `name`, `description` and input schema from the server's tool list; `POST /api/todo-connectors/{id}/preview` accepting an optional `todo_id`, returning the rendered `create_args` and `update_args` for that todo or for a sample todo without contacting the server; and `POST /api/todo-connectors/{id}/test-push`, which SHALL call `create_tool` once with a sample todo titled `telebrain 連線測試` and return the rendered arguments, the result text truncated to 500 characters, and the extracted external id or the error. Calls to the external server SHALL time out after 30 seconds and SHALL return HTTP 502 with `error` on connection, protocol or tool errors. Invalid input SHALL return HTTP 400 with `error`, an unknown id HTTP 404, and an unavailable store HTTP 503.

The system SHALL also expose `POST /api/todo-connectors/tools` under the same same-origin check, accepting a JSON body with a required `url`, an optional string `token`, and an optional integer `id`, and returning the same tool list shape as `POST /api/todo-connectors/{id}/tools` without creating or modifying any connector. The `url` SHALL be validated with the same http or https rule as connector storage, and an invalid `url` SHALL return HTTP 400 with `error`. When `token` is a non-empty string the call SHALL use it. Otherwise the call SHALL use the stored token only when `id` names an existing connector whose stored URL equals the trimmed `url`; in every other case the call SHALL send no token. An `id` that names no connector SHALL return HTTP 404. The settings panel's tool list action SHALL use this endpoint with the form's current URL, the token field when it is being entered, and the id of the connector being edited, so a connector does not need to be saved before reading its tool list; when the URL field is empty the panel SHALL show `請先填寫 MCP 網址` without sending a request.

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

#### Scenario: Empty URL in the panel

- **WHEN** the operator selects `讀取工具清單` while the MCP URL field is empty
- **THEN** the panel shows `請先填寫 MCP 網址` and sends no request
