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