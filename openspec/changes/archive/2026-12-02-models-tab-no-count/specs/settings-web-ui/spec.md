## MODIFIED Requirements

### Requirement: Model catalog view in Models section

The Models section SHALL show one tab per known profile (`claude-code`, `cursor`, `codex`, `agy`); tab labels SHALL show the profile name only, without a model count. The `claude-code` tab SHALL load its cached list automatically (`GET /api/models?profile=claude-code`, no `refresh`) whenever the Models section becomes active. Every other profile SHALL load its cached list automatically (`GET /api/models?profile=<name>`, no `refresh`) the first time its tab is shown, and SHALL request `refresh=1` only when the operator activates its refresh control. While a refresh request is in flight, the refresh control SHALL be disabled and SHALL show a loading state. Each tab SHALL offer a search field, a show-all toggle and a summary of enabled and total models. By default the list SHALL show enabled models only; with show-all on or a non-empty search it SHALL show every matching model, marking disabled ones as disabled. Toggling a model's checkbox SHALL call `PUT /api/models/toggle` for that `(profile, model_id)`; on success the row SHALL briefly show `已生效`, and on failure the checkbox SHALL revert to its prior state and an error SHALL be shown. When a refresh request fails, the tab SHALL keep showing its previous list and SHALL display the error text.

#### Scenario: Opening Models section loads Claude Code list automatically

- **WHEN** the operator opens the Models section
- **THEN** the `claude-code` tab's model list is populated without the operator clicking anything

#### Scenario: CLI-backed profile shows its cached list

- **GIVEN** the `cursor` profile has stored models
- **WHEN** the operator opens the `cursor` tab
- **THEN** the tab shows the stored models without the operator clicking refresh
- **AND** no `refresh=1` request has been made for `cursor`

#### Scenario: Opening Agent section does not show the catalog

- **WHEN** the operator opens the Agent section
- **THEN** the model catalog is not visible in that section

#### Scenario: Refresh button shows loading state

- **WHEN** the operator activates the `cursor` refresh control
- **THEN** that control is disabled and shows a loading indication until the request completes

#### Scenario: Tab labels carry no count

- **GIVEN** the `claude-code` list has loaded with 13 enabled models
- **WHEN** the operator looks at the Models section tabs
- **THEN** the `claude-code` tab label shows only the profile name, and the enabled and total counts appear only in the tab's summary
