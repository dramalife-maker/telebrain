## ADDED Requirements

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
