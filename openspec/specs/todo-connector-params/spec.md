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

The connector dialog SHALL let the operator define, edit and remove connector parameters in the mapping step as described by the three-step connector dialog, saved together with the connector. Each todo type in settings SHALL offer a `給大腦的說明` textarea limited to 1000 characters that saves the type's `ai_instruction`. The console todo editor dialog SHALL always show a parameter table with the columns `key` and `value`. It SHALL list first one row per parameter of the connector resolved from the todo's current type, showing the raw key (not translated; `label` and `description` as the key's tooltip) with `*` when required and `default` as the value placeholder; these keys SHALL NOT be renamed or removed. It SHALL then list every other key stored in the todo's params as a row whose key is an editable input with a trash icon button that removes the row; an `新增參數` button with the plus icon SHALL add such a row. A connector parameter with cached options SHALL be a select showing option labels and storing option values, keeping and showing the stored value when it is not among the options. A `看 JSON` toggle SHALL show the params as they would be saved. Clearing a value SHALL remove that key when saving. When the type changes, rows of keys the new connector does not define SHALL stay as editable rows with their values. On saving the dialog SHALL send the changed keys as `params` (an empty string for a removed or cleared key), and a blank or duplicate key SHALL block saving with an error on the table. `POST /api/todos` and `PATCH /api/todos/{id}` SHALL accept `params` with the same merge and limit rules as `mytodo_update`, and todo responses SHALL include `params`.

#### Scenario: Edit a todo's parameter in the console

- **GIVEN** type `工作` routes to a connector with parameter `assignee` labeled `指派人`
- **WHEN** the operator opens a `工作` todo, enters `wynne` in the row `assignee *` and saves
- **THEN** the todo's params contain `{"assignee":"wynne"}`

#### Scenario: No connector still shows stored params

- **GIVEN** a todo with params `{"ticket_url":"https://notion.so/abc"}` whose type routes to no connector and no default connector is set
- **WHEN** the operator opens it
- **THEN** the parameter table shows the row `ticket_url` with its value, removable, and an `新增參數` button

#### Scenario: Choose a project from cached options

- **GIVEN** type `工作` routes to a connector whose `project` parameter has cached options `工作 (p-1)` and `個人 (p-2)`
- **WHEN** the operator opens a `工作` todo, chooses `個人` and saves
- **THEN** the todo's params contain `{"project":"p-2"}`

#### Scenario: Remove an extra key

- **GIVEN** a todo with params `{"ticket_url":"x","assignee":"wynne"}` whose connector defines only `assignee`
- **WHEN** the operator removes the `ticket_url` row and saves
- **THEN** the request sends `params` `{"ticket_url":""}` and the stored params are `{"assignee":"wynne"}`

#### Scenario: Duplicate key blocks saving

- **WHEN** the operator adds a row with key `assignee` while `assignee` is already listed and saves
- **THEN** saving is blocked with an error on the parameter table


<!-- @trace
source: todo-editor-two-column
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - controllers/inbox/controller.go
  - controllers/todosync/controller.go
  - docs/design/frontend.md
  - routers/miniapp.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/shared/todo-params.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/todos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/todosync/controller_test.go
  - routers/miniapp_test.go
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

---
### Requirement: Three-step connector dialog

Adding or editing a todo connector in Settings SHALL use a centered dialog with three steps shown as a progress bar — `連線`, `對應欄位`, `試推與儲存` — and fixed `上一步`/`下一步` controls. The connection step SHALL ask for a name, the MCP URL and the access token with plain-language help and SHALL offer `連線並自動設定`, which reads the connector's tools and requests the AI suggestion. The mapping step SHALL let the operator choose the create tool from the fetched tool list, map each of the tool's input fields to a todo field (title, content, due, start), a fixed value, or `每筆待辦自行填寫`, choose each status value from a list when the tool schema enumerates them, and keep the update tool, external id path and raw argument templates under an `進階` section. Choosing `每筆待辦自行填寫` SHALL define a connector parameter in place with its label, default, required flag and options source, showing the cached options and a refresh control. The last step SHALL show a plain-language summary, warnings for parameters that will use defaults, a test push, a list of todo types to apply the connector to with an editable `給大腦的說明` for each, and an enable checkbox, and saving SHALL store the connector and update each chosen type's connector and instruction. When the AI suggestion fails, the mapping step SHALL start empty and remain operable through the same lists.

#### Scenario: AI fills the mapping

- **GIVEN** a fake MCP server with `create_task(title, due, notes, project)` and `list_projects`
- **WHEN** the operator enters the URL and token and chooses `連線並自動設定`
- **THEN** the mapping step shows `create_task` selected, title, due and notes mapped to the todo's title, due and content, and `project` as a per-todo parameter whose options source is `list_projects`

#### Scenario: Apply to a todo type with a drafted instruction

- **GIVEN** the mapping defines a required `project` parameter
- **WHEN** the operator reaches the last step and ticks the type `工作`
- **THEN** a drafted instruction for `工作` mentions choosing a project from the list and asking the operator when unsure, and saving stores it as that type's `ai_instruction` with this connector

#### Scenario: Suggestion fails

- **WHEN** the AI suggestion returns an error
- **THEN** the mapping step shows the fetched tools with empty mappings and the error, and the operator can still choose tools and fields from lists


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
### Requirement: AI suggestion proposes parameters and instructions

`POST /api/todo-connectors/suggest` SHALL, in addition to the tools and argument templates it returns today, return proposed per-todo parameters (name, label, description, required, default and an `options_source` when a listing tool fits), a field mapping for the create tool, a status mapping, and a drafted `給大腦的說明` built from the proposed parameters. For every parameter with an options source, the draft SHALL state that its value must be one of the options returned by `mytodo_type_list` for that todo type, that the brain must not look the options up with other tools or MCP servers, and that it fills the option value rather than the label. The suggestion SHALL keep running only on backends allowed for untrusted turns, as today.

#### Scenario: Listing tool becomes an options source

- **GIVEN** the tool list contains `create_task` with a `project` field and `list_projects`
- **WHEN** the suggestion runs
- **THEN** it proposes a `project` parameter whose `options_source.tool` is `list_projects`

#### Scenario: Draft names the only source of choices

- **WHEN** the suggestion drafts the instruction for a type using a `project` parameter with an options source
- **THEN** the draft says to pick `project` only from the `mytodo_type_list` options of that type, not to query other tools, and to fill the option value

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
### Requirement: Parameter options can be fetched before saving

The system SHALL expose `POST /api/todo-connectors/options-preview` under the same same-origin check as the other connector APIs, accepting a JSON body with a required `url`, an optional string `token`, an optional integer `id` and a required `options_source` object validated by the same rules as a saved parameter's `options_source`. The token SHALL be chosen by the same rule as `POST /api/todo-connectors/tools`. The call SHALL read and clean the options by the same rules as a cached fetch (list, value and label paths, the 200-item and 500-character limits, control characters, label truncation, duplicate values) and SHALL return `options` as `value` and `label` pairs. A failed fetch SHALL return HTTP 200 with empty `options` and `options_error` with the token masked. An invalid `url` or `options_source` SHALL return HTTP 400 with `error`, and an `id` that names no connector HTTP 404. The call SHALL NOT create or modify a connector and SHALL NOT write the options cache.

The connector dialog SHALL fetch options through this endpoint for every suggested parameter that has an `options_source` right after an AI suggestion is applied, and SHALL offer `抓取選項` on a parameter whose source is not yet saved. A parameter whose saved `options_source` is unchanged SHALL keep using `POST /api/todo-connectors/{id}/params/{name}/refresh-options`. Fetched options SHALL turn the parameter's default value into a select.

#### Scenario: Options appear before the first save

- **GIVEN** no connector is saved and the AI suggests a `project` parameter whose `options_source` points to a fake `list_projects` tool returning three projects
- **WHEN** the suggestion is applied
- **THEN** the `project` default value is a select listing the three projects
- **AND** `GET /api/todo-connectors` still returns no connectors

#### Scenario: Failed preview fetch

- **WHEN** the panel posts an `options_source` whose tool returns an error
- **THEN** the response is HTTP 200 with empty `options` and `options_error` not containing the token


<!-- @trace
source: connector-test-push-flow
updated: 2026-12-03
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
-->

---
### Requirement: Test push saves the dialog and uses parameter values

Before `試推一筆` and `預覽參數`, the connector dialog SHALL save its current contents: a new connector SHALL be created disabled, and an existing connector SHALL be updated with the dialog's values without changing whether it is enabled. After the save the dialog SHALL re-render the parameter rows as saved. The test push confirmation SHALL list every parameter of the connector with its default value filled in, as a select when options are known, and SHALL send the values as `params`.

`POST /api/todo-connectors/{id}/test-push` SHALL accept an optional JSON body with `params`, an object of string values. The sample todo's value for each parameter SHALL be the non-blank value in `params`, otherwise the connector's non-blank `default`, otherwise blank. When a required parameter is still blank the response SHALL be HTTP 400 with `error` naming the missing parameters by label, and the external service SHALL NOT be called. Names in `params` that the connector does not define SHALL be ignored.

#### Scenario: Test push uses the default

- **GIVEN** a connector whose `create_args` is `{"project": "{{param.project}}"}` and whose `project` parameter has default `MIR`
- **WHEN** the panel posts `{}` to its test-push
- **THEN** the create tool is called with `{"project": "MIR"}`

#### Scenario: Value chosen in the confirmation

- **GIVEN** the same connector
- **WHEN** the operator picks `TOP` for `專案` in the test push confirmation and confirms
- **THEN** the create tool is called with `{"project": "TOP"}`

#### Scenario: Missing required parameter

- **GIVEN** a connector whose required `project` parameter, labelled `專案`, has no default
- **WHEN** the panel posts `{}` to its test-push
- **THEN** the response is HTTP 400 with `error` containing `專案`
- **AND** the external service receives no call

#### Scenario: Edited connector is saved before the push

- **GIVEN** a saved connector being edited whose create tool field was changed to `create_task_v2`
- **WHEN** the operator confirms `試推一筆`
- **THEN** the connector is saved with `create_task_v2` before the test push request
- **AND** the push calls `create_task_v2`

<!-- @trace
source: connector-test-push-flow
updated: 2026-12-03
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
-->

---
### Requirement: AI suggestion samples read-only option sources

After the agent's suggestion is parsed, for each suggested parameter with an `options_source`, the system SHALL call that tool once on the server with the suggestion's arguments when the tool is read-only, and SHALL NOT call it otherwise. A tool is read-only when its MCP annotations set `readOnlyHint` true, or when they do not set `destructiveHint` true and its name starts with `list`, `get`, `search`, `find`, `query` or `fetch` (ignoring case). From the result the system SHALL build a shape description holding only the paths, JSON types and key names of the structured content or of the text parsed as JSON, at most 3 levels deep and at most 50 keys per level, and SHALL NOT include any value. It SHALL ask the agent, with that shape, to choose `list_path`, `value_path` and `label_path`, SHALL parse the result with the chosen paths by the rules of the options cache, and SHALL use the chosen paths and return the parsed `options` with the suggested parameter only when that parse succeeds. When the tool is not called, the call fails, the agent fails or the parse fails, the suggestion SHALL keep the first proposed paths and SHALL return `options_note` for that parameter saying why (`工具未標示唯讀，未試抓`, the fetch error, or the parse error), with the token masked. The suggestion SHALL still succeed in every one of these cases. The whole suggestion, including these calls, SHALL stay within the existing suggestion timeout.

#### Scenario: Paths come from the real result

- **GIVEN** a fake server whose read-only `list_projects` returns `{"result":{"items":[{"key":"MIR","title":"MIR 專案"}]}}` and an agent that first guesses `list_path` `projects`
- **WHEN** the suggestion is made and the agent, given the shape, picks `result.items`, `key` and `title`
- **THEN** the suggested `project` parameter has `list_path` `result.items` and returns one option `MIR` labelled `MIR 專案`

#### Scenario: Shape carries no values

- **WHEN** the system asks the agent to choose the paths for that result
- **THEN** the prompt contains `result.items`, `key` and `title` and does not contain `MIR 專案`

#### Scenario: Tool that may write is not called

- **GIVEN** a suggested options source `sync_projects` without annotations
- **WHEN** the suggestion is made
- **THEN** `sync_projects` is not called and the parameter's `options_note` is `工具未標示唯讀，未試抓`


<!-- @trace
source: connector-options-sample
updated: 2026-12-03
code:
  - CHANGELOG.md
  - application/todosync/query/connector.go
  - application/todosync/query/suggest.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/batch11.go
  - controllers/todosync/controller.go
  - domain/todosync/connector.go
  - domain/todosync/options.go
  - domain/todosync/options_sample.go
  - domain/todosync/suggest.go
  - services/todosync/remote.go
tests:
  - application/todosync/unit_test/query/suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - domain/todosync/options_sample_test.go
  - services/todosync/remote_test.go
-->

---
### Requirement: Options fetch errors show where lists are

When a fetch of options finds no list at `list_path`, the error SHALL list up to 5 paths, at most 3 levels deep, where the result holds a list, as `選項來源的回傳在 <list_path> 找不到清單；回傳裡的清單在：<path>、<path>`, or `回傳裡沒有清單` when there is none, and SHALL NOT include any value of the result. When the structured content has no list at `list_path`, the fetch SHALL read the text content parsed as JSON before failing. The connector dialog SHALL show each listed path as a control that sets the parameter's `list_path` to it. Every failed fetch of options SHALL be logged at WARN with the connector id, parameter name, tool name and error, without the token or the result.

#### Scenario: Error names the real list

- **GIVEN** an options source with `list_path` `projects` whose tool returns `{"data":{"items":[{"id":"1"}]}}`
- **WHEN** the options are fetched
- **THEN** the error is `選項來源的回傳在 projects 找不到清單；回傳裡的清單在：data.items`

#### Scenario: Text JSON is read when structured content lacks the list

- **GIVEN** a tool result whose structured content is `{"ok":true}` and whose text is `{"projects":[{"id":"1","name":"A"}]}`
- **WHEN** the options are fetched with `list_path` `projects`
- **THEN** one option `1` labelled `A` is returned

<!-- @trace
source: connector-options-sample
updated: 2026-12-03
code:
  - CHANGELOG.md
  - application/todosync/query/connector.go
  - application/todosync/query/suggest.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/batch11.go
  - controllers/todosync/controller.go
  - domain/todosync/connector.go
  - domain/todosync/options.go
  - domain/todosync/options_sample.go
  - domain/todosync/suggest.go
  - services/todosync/remote.go
tests:
  - application/todosync/unit_test/query/suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - domain/todosync/options_sample_test.go
  - services/todosync/remote_test.go
-->