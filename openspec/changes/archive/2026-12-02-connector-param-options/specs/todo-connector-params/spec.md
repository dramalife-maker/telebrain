## ADDED Requirements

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
