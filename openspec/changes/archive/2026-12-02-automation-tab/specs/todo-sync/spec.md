## MODIFIED Requirements

### Requirement: Sync status

`GET /api/todo-sync/status` SHALL return whether a run is in progress and, per connector, the last run start and end times, the number of successful creates and updates, the number of failures in the last run, the last error, the number of todos with a pending failure, `missing_todos` and `missing_params`. `missing_todos` SHALL be the number of todos that are open or doing and whose push to that connector is held because a required parameter is blank; `missing_params` SHALL list, per parameter label, how many of those todos lack it as `{ "label": <label>, "todos": <count> }`, and a todo that lacks two parameters SHALL be counted under both. Both SHALL be read from the links held by the last runs, so a todo whose parameter was filled stays counted until the next run pushes it.

#### Scenario: Status after a partial failure

- **GIVEN** the last run created 2 items and failed 1
- **WHEN** the panel requests `GET /api/todo-sync/status`
- **THEN** that connector shows 2 successes, 1 failure and the last error

#### Scenario: Status counts todos held for a missing parameter

- **GIVEN** a connector with the required parameter `專案` and two open todos with that parameter blank, held by the last run
- **WHEN** the panel requests `GET /api/todo-sync/status`
- **THEN** that connector shows `missing_todos` 2 and `missing_params` `[{ "label": "專案", "todos": 2 }]`

#### Scenario: Finished todos are not counted

- **GIVEN** a todo held for a missing parameter that has since been completed
- **WHEN** the panel requests `GET /api/todo-sync/status`
- **THEN** that connector's `missing_todos` does not count it
