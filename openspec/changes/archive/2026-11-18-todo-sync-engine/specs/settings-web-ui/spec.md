## ADDED Requirements

### Requirement: Sync status in the external sync group

The `外部同步` group SHALL show, per connector, the last sync time in `scheduler.timezone`, the success and failure counts of the last run, the last error when present, and the number of todos waiting to retry. It SHALL show `立即同步`, which SHALL send `POST /api/todo-sync/run`, show `同步中…` while the status reports a run in progress, and refresh the status when the run ends. HTTP 409 SHALL show `正在同步，請稍候`.

#### Scenario: Manual sync

- **WHEN** the operator selects `立即同步`
- **THEN** the panel posts `/api/todo-sync/run` and shows `同步中…` until the status reports no run in progress

#### Scenario: Failure is visible

- **GIVEN** the last run of a connector failed 1 item with error `project_id 無效`
- **WHEN** the operator opens the group
- **THEN** the connector shows 1 failure and `project_id 無效`