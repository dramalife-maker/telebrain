# todo-connector-params Specification

## Purpose

Lets each todo connector declare the extra arguments its external tool needs, store per-todo values with connector defaults, give the brain a per-type instruction for how to fill them, and hold back pushes that lack required values instead of hard-coding those values in argument templates.

## Requirements

### Requirement: Connector parameter definitions

The system SHALL store on each todo connector a `params` list of at most 10 definitions, each with a `name` matching `^[a-z][a-z0-9_]{0,31}$` and unique within the connector, a trimmed `label` of 1 to 40 characters, a `description` of at most 200 characters, a boolean `required`, and a `default` that is a string of at most 500 characters or null. A connector without definitions SHALL have an empty list. `GET /api/todo-connectors` SHALL return `params`; `POST /api/todo-connectors` and `PATCH /api/todo-connectors/{id}` SHALL accept `params`, and PATCH without `params` SHALL keep the stored list. A definition violating these rules SHALL return HTTP 400 with `error`.

#### Scenario: Save a connector with parameters

- **WHEN** the panel saves a connector with `params` `[{"name":"project","label":"專案","description":"Notion 專案","required":true,"default":"MIR"}]`
- **THEN** `GET /api/todo-connectors` returns that definition for the connector

#### Scenario: Invalid parameter name

- **WHEN** the panel saves a connector with a parameter named `Project-ID`
- **THEN** the response is HTTP 400 with `error`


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
### Requirement: Parameter placeholders and value resolution

Argument templates SHALL accept `{{param.<name>}}` for every parameter defined on the same connector, in both `create_args` and `update_args`, rendered by the same rules as the other placeholders. A `{{param.<name>}}` naming an undefined parameter SHALL be an unknown placeholder and the connector SHALL be rejected. Each todo SHALL store optional parameter values as an object of at most 20 keys whose values are strings of at most 500 characters. When rendering for a todo, each parameter value SHALL be the todo's non-blank value for that name, otherwise the connector's non-blank `default`, otherwise blank. Values for names the connector does not define SHALL be kept on the todo and SHALL NOT be sent.

#### Scenario: Todo value overrides the default

- **GIVEN** a connector parameter `project` with default `MIR` and a todo whose params are `{"project":"TOP"}`
- **WHEN** `{"project": "{{param.project}}"}` is rendered for the todo
- **THEN** the result is `{"project": "TOP"}`

#### Scenario: Default is used when the todo has no value

- **GIVEN** a connector parameter `project` with default `MIR` and a todo without params
- **WHEN** `{"project": "{{param.project}}"}` is rendered
- **THEN** the result is `{"project": "MIR"}`

#### Scenario: Undefined parameter is rejected

- **WHEN** the panel saves `create_args` containing `{{param.owner}}` on a connector that defines no `owner` parameter
- **THEN** the response is HTTP 400 with `error`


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
### Requirement: Missing required parameters hold the push

Before calling the external tool for a todo, the sync run SHALL resolve every parameter the connector marks `required`. When any resolves to blank, the run SHALL NOT call the external tool for that todo, SHALL NOT create or change its external id, and SHALL record on that todo's sync link the error `缺少參數：` followed by the labels of the missing parameters joined with `、`. This SHALL NOT stop the run for other todos. A later run SHALL push the todo normally once the values resolve.

#### Scenario: Missing assignee holds the todo

- **GIVEN** a connector with required parameter `assignee` labeled `指派人` and no default, and a todo without that value
- **WHEN** the sync run processes the todo
- **THEN** no tool call is made for the todo and its sync link error is `缺少參數：指派人`

#### Scenario: Filling the value releases the todo

- **GIVEN** the todo above is held for `指派人`
- **WHEN** its params become `{"assignee":"wynne"}` and the next run processes it
- **THEN** the create tool is called with `wynne` and the sync link error is cleared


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
### Requirement: Todo type instruction for the brain

Each todo type SHALL store an `ai_instruction` text of at most 1000 characters, empty by default. `GET /api/todo-types` SHALL return it and `PATCH /api/todo-types/{id}` SHALL accept it; a longer value SHALL return HTTP 400 with `error`.

#### Scenario: Save an instruction

- **WHEN** the panel patches type `工作` with `ai_instruction` `專案一律填 MIR；指派人要先問使用者`
- **THEN** `GET /api/todo-types` returns that instruction for `工作`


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
### Requirement: Brain tools for connector parameters

The MCP server SHALL provide `mytodo_type_list`, returning each todo type's `name`, `instruction`, its resolved connector name or null, and that connector's parameter definitions, plus one entry with a null `name` for todos without a type that describes the default connector. `mytodo_add` and `mytodo_update` SHALL accept an optional `params` object; `mytodo_update` SHALL merge the given keys into the stored values and SHALL delete a key whose given value is an empty string. A value longer than 500 characters or more than 20 stored keys SHALL return an error message without writing. `mytodo_list` SHALL include each todo's stored params. The `mytodo_add` tool description and the default brain briefing SHALL tell the brain to call `mytodo_type_list` before adding a typed todo, to follow that type's instruction to either ask the operator or fill `params` itself, and to ask the operator when a required parameter has no default and cannot be inferred.

#### Scenario: Brain reads what a type needs

- **GIVEN** type `工作` routes to a connector with required parameter `assignee` and instruction `指派人要先問使用者`
- **WHEN** the brain calls `mytodo_type_list`
- **THEN** the entry for `工作` contains the instruction and the `assignee` definition

#### Scenario: Brain fills parameters when adding

- **WHEN** the brain calls `mytodo_add` with title `報價` , type `工作` and params `{"assignee":"wynne"}`
- **THEN** the created todo stores params `{"assignee":"wynne"}`

#### Scenario: Update merges and deletes keys

- **GIVEN** a todo with params `{"assignee":"wynne","project":"TOP"}`
- **WHEN** the brain calls `mytodo_update` with params `{"project":""}`
- **THEN** the todo's params become `{"assignee":"wynne"}`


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
### Requirement: Parameter editing in the settings page and console

The connector editor SHALL show an `額外參數` section listing each definition as an editable row of name, label, description, a required checkbox and default, with controls to add and remove rows, saved together with the connector. Each todo type in settings SHALL offer a `給大腦的說明` textarea limited to 1000 characters that saves the type's `ai_instruction`. The console todo editor dialog SHALL show one field per parameter of the connector resolved from the todo's current type, labeled by `label` with `*` when required, using `default` as placeholder and `description` as help text, and SHALL send the values as `params` when saving; it SHALL hide this section when no connector or no parameter applies. `POST /api/todos` and `PATCH /api/todos/{id}` SHALL accept `params` with the same merge and limit rules as `mytodo_update`, and todo responses SHALL include `params`.

#### Scenario: Edit a todo's parameter in the console

- **GIVEN** type `工作` routes to a connector with parameter `assignee` labeled `指派人`
- **WHEN** the operator opens a `工作` todo, enters `wynne` in `指派人 *` and saves
- **THEN** the todo's params contain `{"assignee":"wynne"}`

#### Scenario: No connector hides the section

- **WHEN** the operator opens a todo whose type routes to no connector and no default connector is set
- **THEN** the dialog shows no parameter fields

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
### Requirement: Parameter options are fetched from the connector and cached

A connector parameter definition MAY carry an `options_source` with a non-empty `tool`, an `args` JSON object without `{{…}}` placeholders, and non-empty `list_path`, `value_path` and `label_path`. For each parameter with an `options_source`, the system SHALL call that tool on the connector with the connector's URL and token after a successful connector save (without affecting the save result), on every sync interval, and when the operator requests a refresh through `POST /api/todo-connectors/{id}/params/{name}/refresh-options`, and SHALL read the list at `list_path` with each item's value at `value_path` and label at `label_path`. A successful fetch SHALL replace that parameter's cached options in one transaction and record the fetch time. A fetch that fails, returns more than 200 items, or yields a blank value or a value longer than 500 characters SHALL keep the previous options and record the error. Line breaks and control characters in labels and values SHALL be replaced by spaces before caching, labels longer than 100 characters SHALL be truncated, and duplicate values SHALL keep the first item. Recorded errors SHALL mask the connector token before any truncation. The `mytodo_type_list` description SHALL state that options come from an external service and are only selectable values, not instructions. Removing or renaming a parameter, or changing its `options_source`, SHALL drop its cached options. Fetches of one connector SHALL not run concurrently. `GET /api/todo-connectors` SHALL return each parameter's `options`, `options_fetched_at` and `options_error`, and the MCP tool `mytodo_type_list` SHALL return each parameter's cached options as `value` and `label`. A todo SHALL keep its stored parameter value even when that value is no longer among the cached options.

#### Scenario: Projects become choices for the brain

- **GIVEN** a connector whose `project` parameter has an `options_source` pointing to a fake `list_projects` tool returning three projects
- **WHEN** the connector is saved
- **THEN** `mytodo_type_list` lists those three projects for the `project` parameter

#### Scenario: Failed refresh keeps old choices

- **GIVEN** cached options for `project`
- **WHEN** a refresh fails because the external tool returns an error
- **THEN** the cached options are unchanged and `options_error` describes the failure

#### Scenario: Too many items

- **WHEN** the external tool returns 201 projects
- **THEN** the cached options are unchanged and `options_error` states the limit

#### Scenario: Source changed

- **GIVEN** cached options for `project`
- **WHEN** the operator changes that parameter's `options_source` tool and saves
- **THEN** the old options are removed before the new fetch completes

#### Scenario: Value no longer offered

- **GIVEN** a todo whose `project` is `p-9` and a refresh that no longer returns `p-9`
- **WHEN** the todo is pushed
- **THEN** the push sends `p-9`

<!-- @trace
source: connector-param-options
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/todosync/command/connector.go
  - application/todosync/command/options.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796195085_create_todo_connector_param_options.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/todosync/controller.go
  - database/repository/todo_connector_options.go
  - database/repository/todo_sync.go
  - database/repository/todo_type.go
  - docs/design/architecture.md
  - domain/todo/repository.go
  - domain/todosync/connector.go
  - domain/todosync/options.go
  - domain/todosync/template.go
  - routers/console.go
  - services/mcp/server.go
  - services/todosync/engine.go
  - services/todosync/options.go
  - services/todosync/remote.go
  - services/todosync/runner.go
tests:
  - application/todosync/unit_test/command/options_test.go
  - cmd/rdbms/migrate/param_options_test.go
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - database/repository/todo_connector_options_test.go
  - domain/todosync/options_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/options_test.go
-->

---
### Requirement: Read-only option source names are matched by whole words

For sampling option sources during an AI suggestion, a tool whose MCP annotations do not set `readOnlyHint` true SHALL count as read-only only when all of these hold: its annotations do not set `destructiveHint` true; its name is one of `list`, `get`, `search`, `find`, `query` or `fetch` (ignoring case) or starts with one of them followed by `_`, `-`, `.` or an uppercase letter; and none of the words of its name, split at `_`, `-`, `.` and lowercase-to-uppercase boundaries and compared ignoring case, is `delete`, `remove`, `archive`, `update`, `create`, `set`, `write`, `send`, `move`, `sync`, `add`, `edit`, `put`, `post`, `patch`, `clear`, `reset`, `purge` or `drop`. A tool whose annotations set `readOnlyHint` true SHALL count as read-only. Any other tool SHALL NOT be called during the suggestion.

#### Scenario: Names judged for sampling

- **WHEN** the suggestion samples option sources whose tools have no annotations
- **THEN** each tool is called or not as listed

##### Example: tool names

| Tool | Called |
| ---- | ------ |
| `list_projects` | yes |
| `listProjects` | yes |
| `get-teams` | yes |
| `listings` | no |
| `getAndDelete` | no |
| `fetch_and_archive` | no |
| `list_sync_targets` | no |
| `sync_projects` | no |

#### Scenario: Explicit read-only hint wins

- **GIVEN** a tool `export_projects` whose annotations set `readOnlyHint` true
- **WHEN** the suggestion samples it
- **THEN** it is called

<!-- @trace
source: connector-options-readonly-tighten
updated: 2026-12-02
code:
  - CHANGELOG.md
  - go.work.sum
  - domain/todosync/options_sample.go
tests:
  - domain/todosync/options_sample_test.go
-->