## ADDED Requirements

### Requirement: External sync section in the Automation tool

The external sync section of the Automation tool (defined by the control-console-shell capability) SHALL show the sync interval in hours, the default connector select (`不同步` or a connector), `立即同步`, `＋ 新增外部同步` and one card per connector with edit and delete controls. The Settings tool SHALL NOT list an external sync group, and the todo types SHALL NOT be given a connector there: the types a connector applies to are chosen on the last step of the connector dialog and shown on its card. Changes SHALL call the APIs immediately, SHALL NOT count as unsaved edits, and SHALL NOT mark settings pending application. Adding or editing a connector SHALL open the three-step connector dialog defined by the todo-connector-params capability. `預覽參數` on its last step SHALL show the rendered templates. `試推一筆` SHALL first confirm in the shared dialog that a real item will be created on the external service, naming that a connector not saved yet is saved first without being enabled, then show the result and the external id or the error. Deleting a connector SHALL require confirmation naming it.

#### Scenario: Test push asks first

- **WHEN** the operator selects `試推一筆`
- **THEN** a confirmation dialog states that a real item will be created
- **AND** no test-push request is sent until the operator confirms

#### Scenario: Pick a tool from the server

- **GIVEN** the server lists `create_task` with the input fields `name` and `project_id`
- **WHEN** the operator connects in the dialog and picks `create_task` as the create tool
- **THEN** the mapping step lists `name` and `project_id` as the tool's fields

#### Scenario: Test push saves a new connector first

- **GIVEN** a connector that is not saved yet
- **WHEN** the operator confirms `試推一筆`
- **THEN** the connector is created with `enabled` false and then the test push request is sent for it

#### Scenario: Template error stays editable

- **WHEN** saving returns HTTP 400 naming an unknown placeholder
- **THEN** the error is shown next to the template and the typed template is kept

#### Scenario: Interval is saved at once

- **WHEN** the operator changes the sync interval to 5 and leaves the field
- **THEN** the panel patches `/api/todo-sync/settings` with `interval_hours` 5
- **AND** the Settings save bar stays hidden

### Requirement: Sync status in the external sync section

Each connector card of the external sync section SHALL show the last sync time in `scheduler.timezone`, the success and failure counts of the last run, the last error when present, the number of todos waiting to retry, and the todos held for missing parameters. The section SHALL show `立即同步`, which SHALL send `POST /api/todo-sync/run`, show `同步中…` while the status reports a run in progress, and refresh the status when the run ends. HTTP 409 SHALL show `正在同步，請稍候`.

#### Scenario: Manual sync

- **WHEN** the operator selects `立即同步`
- **THEN** the panel posts `/api/todo-sync/run` and shows `同步中…` until the status reports no run in progress

#### Scenario: Failure is visible

- **GIVEN** the last run of a connector failed 1 item with error `project_id 無效`
- **WHEN** the operator opens the external sync section
- **THEN** the connector's card shows 1 failure and `project_id 無效`

## REMOVED Requirements

### Requirement: External sync group in settings

**Reason**: External sync moved from the Settings tool to the Automation tool; its contents continue in `External sync section in the Automation tool`.

**Migration**: Use the external sync section of the Automation tool (`/?view=schedule&section=sync`).

### Requirement: Sync status in the external sync group

**Reason**: The sync status is shown on the connector cards of the Automation tool; the rules continue in `Sync status in the external sync section`.

**Migration**: Use the connector cards of the external sync section.
