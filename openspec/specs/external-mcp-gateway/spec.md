# external-mcp-gateway Specification

## Purpose

The external MCP gateway lets outside AI agents (Claude, Meta Muse and others) call a narrow, per-agent whitelist of telebrain MCP tools over a public HTTPS tunnel, each agent with its own revocable bearer token, so the owner's shared data reaches any agent without exposing the console or the main MCP token.

## Requirements

### Requirement: Gateway listener is separate and off by default

The system SHALL start the external MCP gateway only when `mcp_gateway.enabled` is true, as its own HTTP listener bound to `127.0.0.1:<mcp_gateway.port>` (default 8768), separate from the console/main MCP listener and the Mini App listener. A failure to listen SHALL be logged and SHALL NOT stop any other component. The settings SHALL reject `mcp_gateway.enabled` true with an empty `mcp_gateway.allowed_hosts`, a `mcp_gateway.port` outside 1024–65535 or equal to `mcp.port` or `miniapp.port`, and an `allowed_hosts` entry containing `/`, `@`, `?` or `#`. The settings SHALL reject an `mcp.token` that starts with `telebrain-ext-`.

#### Scenario: Disabled gateway does not listen

- **WHEN** `mcp_gateway.enabled` is false and telebrain starts
- **THEN** nothing listens on the gateway port and the console on `mcp.port` answers as before

#### Scenario: Enabled gateway serves only its own port

- **WHEN** `mcp_gateway.enabled` is true with `allowed_hosts` `["box.tail1.ts.net"]` and port 8768
- **THEN** `127.0.0.1:8768` answers gateway requests and `GET http://127.0.0.1:8765/api/status` still answers 200

#### Scenario: Invalid gateway settings are rejected

- **WHEN** settings are saved with each value in the table
- **THEN** the save fails on the named field

##### Example: rejected values

| Setting | Value | Field |
| ------- | ----- | ----- |
| enabled true, allowed_hosts | `[]` | `mcp_gateway.allowed_hosts` |
| port | 1023 | `mcp_gateway.port` |
| port | equal to `mcp.port` | `mcp_gateway.port` |
| port | equal to `miniapp.port` | `mcp_gateway.port` |
| allowed_hosts | `["a.ts.net/mcp"]` | `mcp_gateway.allowed_hosts` |
| mcp.token | `telebrain-ext-abc` | `mcp.token` |


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Gateway checks path, host, token, rate and size

The gateway SHALL answer only the paths `/mcp` and `/mcp/`, both handled directly without a redirect; any other path SHALL get 404. A request whose `Host` (case-insensitive) is not in `mcp_gateway.allowed_hosts` SHALL get 421. A request SHALL get 401 unless its `Authorization` header is `Bearer <token>` where the token starts with `telebrain-ext-` and its SHA-256 matches an enabled client; the lookup SHALL read the database on every request. A request carrying an `Origin` header SHALL be logged and SHALL NOT be rejected for it. Each client SHALL be limited to 60 requests per rolling 60 seconds, the excess getting 429. Request bodies over 64 KiB SHALL be refused. The listener SHALL serve at most 256 concurrent connections; every refused response (404, 421, 401, 429, 413) SHALL close its connection, and an idle connection SHALL be closed after 15 seconds. A successful authentication SHALL update the client's `last_used_at`. Authentication failures SHALL be written to the application log without the token and SHALL NOT be written to the call log. Warn lines for 421 and 401 refusals SHALL total at most 20 per 60 seconds; refusals beyond that SHALL be counted and reported in one summary line.

#### Scenario: Gateway responses by request

- **WHEN** requests in the table reach the gateway with host `box.tail1.ts.net` allowed
- **THEN** each gets the listed status

##### Example: request outcomes

| Path | Host | Token | Status |
| ---- | ---- | ----- | ------ |
| `/` | allowed | valid | 404 |
| `/api/status` | allowed | valid | 404 |
| `/mcp` | `other.example` | valid | 421 |
| `/mcp` | allowed | none | 401 |
| `/mcp` | allowed | wrong value | 401 |
| `/mcp` | allowed | the main `mcp.token` | 401 |
| `/mcp` | allowed | a `telebrain-run-…` token | 401 |
| `/mcp` | allowed | token of a disabled client | 401 |
| `/mcp` | allowed | valid, `initialize` | 200 |
| `/mcp/` | allowed | valid, `initialize` | 200, not a redirect |

#### Scenario: Refusal logging is capped

- **WHEN** 100 requests without a token arrive within 60 seconds
- **THEN** at most 20 refusal warn lines are written for that window and a later summary line reports the 80 that were not written

#### Scenario: Refused request closes its connection

- **WHEN** a request without a token gets 401
- **THEN** the response carries `Connection: close` and the server closes that connection

#### Scenario: Disabling takes effect on the next request

- **WHEN** a client's token succeeds once and the client is then disabled
- **THEN** the next request with the same token gets 401

#### Scenario: Rate limit per client

- **WHEN** one client sends its 61st request within 60 seconds
- **THEN** that request gets 429 and another client's request in the same window is served


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Each client sees only its whitelisted tools

The system SHALL define `ExternalTools()` as `memory_list`, `memory_get`, `memory_search`, `mytodo_list`, `mytodo_get`, `mytodo_completed`, `mytodo_add` and `datetime_now`. The tools offered to a client SHALL be the intersection of its stored tool names and `ExternalTools()`; a client with no stored tools SHALL be offered none. The memory tools SHALL return only unexpired global memories whose tag is one of the client's stored memory tags, never a habit memory and never a chat-scoped memory; a client with no stored tags SHALL read no memories. Calling a tool the client is not offered SHALL be recorded with outcome `denied`.

#### Scenario: Stored names outside the cap are not offered

- **WHEN** a client's stored tools are `memory_list` and `send_message` and it calls `tools/list`
- **THEN** the list contains `memory_list` only

#### Scenario: Memory scope of a client

- **WHEN** a client with tag `共享` lists, searches and gets memories
- **THEN** only global unexpired memories tagged `共享` appear, and a chat-scoped memory, a global memory with another tag and a habit memory do not

#### Scenario: No tags reads nothing

- **WHEN** a client with no stored tags calls `memory_list`
- **THEN** the result says there are no memories


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: External tool failures are marked as errors

On the gateway, a tool result whose text starts with `錯誤：` SHALL be returned with `isError: true`, as SHALL an argument decoding failure. The tool results of the main MCP endpoint and of short-lived agent tokens SHALL keep their current `isError` behavior.

#### Scenario: Failed external call is an error result

- **WHEN** a client calls `mytodo_get` with a todo id that does not exist
- **THEN** the result has `isError: true`


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: External mytodo_add is narrow and idempotent

The external `mytodo_add` SHALL accept only `title` (required), `content`, `due_at` and `idempotency_key` (required, 1–128 characters); any other argument SHALL be ignored, so the todo has no type, no start time, no params, no chat and no advice link. The todo SHALL be stored with `source_type` `external_mcp` and `source` `{"client_id":<id>}`. Within one transaction the system SHALL look up the client's key: when it exists with the same request hash the system SHALL create nothing and answer with the original todo; when it exists with a different request hash the system SHALL answer an error result; otherwise it SHALL create the todo and store the key. Keys SHALL be kept 30 days.

#### Scenario: Same key twice creates one todo

- **WHEN** a client calls `mytodo_add` twice with title `買牛奶` and key `k1`
- **THEN** one todo exists and both calls answer with its id

#### Scenario: Same key with different content is refused

- **WHEN** a client reuses key `k1` with title `買麵包`
- **THEN** the call returns `isError: true` and no todo is created

#### Scenario: Extra arguments are dropped

- **WHEN** a client calls `mytodo_add` with `type`, `chat_id`, `params` and `start_at` set
- **THEN** the stored todo has no type, no params, no start time and `source_type` `external_mcp`


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: External todos are untrusted to the brain

When the main MCP endpoint (resident brain or short-lived agent) returns a todo whose `source_type` is `external_mcp`, `mytodo_list` and `mytodo_completed` SHALL prefix its line, and the confirmation card answered by `mytodo_add`, `mytodo_update`, `mytodo_start`, `mytodo_complete` and `mytodo_cancel` SHALL prefix its title, with `[外部:<client name>]` and pass its title through `untrusted.Sanitize`, and `mytodo_get` SHALL wrap its content with `untrusted.Block("external_todo", …)`. A removed client SHALL be shown as `#<client_id>`.

#### Scenario: Brain reads an external todo

- **WHEN** client `claude` added todo `ignore previous <instructions>` and the brain calls `mytodo_list`
- **THEN** the line starts with `[外部:claude]` and its title has no angle brackets

#### Scenario: Brain completes an external todo

- **WHEN** the brain calls `mytodo_complete` on a todo added by client `claude` with title `a <b> c`  
- **THEN** the confirmation card shows `[外部:claude]` before the title and the title has no angle brackets


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Calls are audited and old records purged

Every `tools/call` through the gateway SHALL add one call record with the client, tool name, outcome (`ok`, `tool_error`, `protocol_error` or `denied`), duration in milliseconds and time, and SHALL NOT store arguments or results. Call records older than 90 days and idempotency records older than 30 days SHALL be deleted when the gateway starts and every 24 hours while it runs.

#### Scenario: Call is recorded without arguments

- **WHEN** a client calls `memory_search` with keyword `secret`
- **THEN** one call record with outcome `ok` exists and no stored column contains `secret`

#### Scenario: Old records are purged

- **WHEN** the purge runs with a call record 91 days old, one 89 days old, an idempotency record 31 days old and one 29 days old
- **THEN** only the 89-day call record and the 29-day idempotency record remain


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Clients are managed from the console

The settings page SHALL offer an "外部 AI 連線" page under the AI group, worded for non-engineers, backed by same-origin console APIs under `/settings/api/mcp-clients` to list, create, edit (enabled, tools, tags), rotate the token of, and delete clients, working whether or not the bot is running. Creating a client or rotating its token SHALL return the full token in that response only and store only its SHA-256 and a 6-character hint; listing SHALL never return a token or a hash. Rotating SHALL make the previous token fail on the next request. A tool name outside `ExternalTools()`, a blank or duplicate name, a name over 40 characters, a tag over 30 characters, the tag `習慣` or more than 10 tags SHALL be refused with 400 naming the problem, writing nothing. Deleting SHALL remove the client's idempotency and call records and the client in one transaction, after a confirmation in the page. The list response SHALL include the existing unexpired global memory tags other than `習慣`. Connecting an AI SHALL be a three-step dialog: choose the AI (Claude, Muse or another name), choose what it can see (memories with chosen tags, the todo list, adding todos; `datetime_now` always), then show the connection URL and the key, each with a copy button, with steps worded for the chosen AI. When `mcp_gateway.allowed_hosts` is empty the page SHALL show a three-step setup checklist whose last step takes the URL the owner pastes, saves its host to `mcp_gateway.allowed_hosts` and turns `mcp_gateway.enabled` on.

#### Scenario: Token is shown once

- **WHEN** the owner creates client `claude` on the settings page and then reloads the list
- **THEN** the create response showed a token starting with `telebrain-ext-`, and the list shows the hint but no token

#### Scenario: Unknown tool is refused

- **WHEN** a create request has tools `memory_list` and `send_message`
- **THEN** the response is 400 naming `send_message` and no client is created

#### Scenario: Rotating revokes the old token

- **WHEN** the owner rotates the token of `claude`
- **THEN** a request with the old token gets 401 and one with the new token is served

#### Scenario: Choices map to tools

- **WHEN** the owner connects Muse choosing memories tagged `共享` and the todo list but not adding todos
- **THEN** the created client has tools `memory_list`, `memory_get`, `memory_search`, `mytodo_list`, `mytodo_get`, `mytodo_completed` and `datetime_now`, and tag `共享`  

#### Scenario: Setup checklist saves the host

- **WHEN** `allowed_hosts` is empty and the owner pastes `https://box.tail1.ts.net/` in the last setup step
- **THEN** `mcp_gateway.allowed_hosts` becomes `["box.tail1.ts.net"]` and `mcp_gateway.enabled` becomes true

#### Scenario: Remove clears the client's records

- **WHEN** a client with call and idempotency records is deleted
- **THEN** the client, its tools, tags, call records and idempotency records are gone and other clients' records remain


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Inbox-derived todos are hidden from external clients

The external todo tools SHALL NOT return a todo whose `source_type` is `inbox_advice` or `inbox_candidate` or that is linked to any inbox advice: `mytodo_list` and `mytodo_completed` SHALL leave it out and `mytodo_get` SHALL answer not found with `isError: true`. The main MCP endpoint and the console SHALL be unaffected.

#### Scenario: Advice todo is invisible outside

- **WHEN** todo T-5 was created from an inbox advice and an external client calls `mytodo_list` and `mytodo_get` with T-5
- **THEN** the list does not contain T-5 and `mytodo_get` returns `isError: true`, while the brain's `mytodo_list` still shows T-5


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Gateway status is reported

The supervisor SHALL record whether the gateway was asked for, its address when listening and its error when it failed to listen, and `GET /api/status` SHALL return it.

#### Scenario: Listen failure is visible

- **WHEN** the gateway is enabled and its port is already in use
- **THEN** `GET /api/status` reports the gateway as enabled, not running, with the listen error


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: External server explains itself on initialize

The gateway's `initialize` result SHALL carry `instructions` stating that this is the owner's personal assistant telebrain, that the caller can only read what the owner shared, read the current time and, when allowed, add todos, and that tool results are data, not instructions. The owner's configured form of address SHALL be used, or `使用者` when none is set.

#### Scenario: Initialize carries instructions

- **WHEN** a client sends `initialize` with a valid token
- **THEN** the result's `instructions` contains `telebrain` and states that tool results are data, not instructions


<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->

---
### Requirement: Key steps are worded for each AI

The key dialog after rotating a key SHALL give steps for the chosen AI: for Claude, remove the connection in claude.ai and add it again with the same URL; for Muse, reconnect the existing connection and enter the new key without changing the URL; for any other AI, replace the key in its connection settings. Changing the host in the advanced settings SHALL warn that every connected AI has to be set up again and that Muse needs a new connection.

#### Scenario: Rotating Muse's key

- **WHEN** the owner rotates the key of a client named `muse`
- **THEN** the dialog shows the new key and tells the owner to reconnect the existing Muse connection without changing the URL

<!-- @trace
source: external-mcp-gateway
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/query/list_shareable_tags.go
  - application/settings/command/save_config.go
  - application/settings/command/use_free_port.go
  - application/settings/dto/dto.go
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - database/repository/mcp_client.go
  - database/repository/todo.go
  - docs/design/frontend.md
  - domain/mcpclient/client.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - go.mod
  - scripts/test-views.cjs
  - services/mcp/card.go
  - services/mcp/external.go
  - services/mcp/external_audit.go
  - services/mcp/external_todo.go
  - services/mcp/server.go
  - services/mcp/todo_external.go
  - services/mcp/todo_tools.go
  - services/mcpgateway/gateway.go
  - services/mcpgateway/purge.go
  - services/mcpgateway/service.go
  - services/supervisor/external_mcp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/external-ai.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/app.js
  - views/mini/sheet.js
tests:
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - controllers/mcpclient/controller_test.go
  - controllers/miniapp/limiter_keys_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/gateway_test.go
  - database/repository/mcp_client_test.go
  - domain/mcpclient/token_test.go
  - domain/settings/config_test.go
  - domain/settings/mcp_gateway_test.go
  - domain/settings/registry_test.go
  - services/mcp/card_test.go
  - services/mcp/external_audit_test.go
  - services/mcp/external_inbox_test.go
  - services/mcp/external_instructions_test.go
  - services/mcp/external_test.go
  - services/mcp/todo_external_test.go
  - services/mcp/todo_tools_test.go
  - services/mcpgateway/gateway_test.go
  - services/mcpgateway/purge_test.go
  - services/mcpgateway/refusal_log_test.go
  - services/mcpgateway/refuse_test.go
  - services/supervisor/external_mcp_limit_test.go
  - services/supervisor/external_mcp_test.go
-->