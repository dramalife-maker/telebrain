## MODIFIED Requirements

### Requirement: Schedule list with status filters

The Schedule tool SHALL use the list-detail layout. The list column SHALL show the heading `排程` with the total count `<n> 個`, a `role="tablist"` of filters for the states `全部`, `啟用中`, `已暫停`, `上次失敗` and `已結束`, each a `role="tab"`, and one button per schedule. Each filter SHALL show the short label `全部`, `啟用`, `暫停`, `失敗` or `結束` followed by its count in a muted color, and SHALL have the accessible name of its full state name and count, such as `上次失敗 1`. The filters SHALL stay on one row at the default list column width. The panel SHALL load schedules with `GET /api/schedules?status=all` and filter them in the page. A schedule's state SHALL be `已結束` when `status` is `done`, otherwise `已暫停` when `paused_at` is set, otherwise `上次失敗` when `last_result` is `failed`, otherwise `啟用中`. `全部` SHALL include every schedule and SHALL be selected when the tool opens. Each schedule button SHALL show the title, a state badge with the full state name, the plain-language rule with the agent name for agent schedules, and the next run. The selected schedule button SHALL have `aria-current="true"`. When the filter matches no schedule the list SHALL show `沒有「<full state name>」的排程。`. When loading fails the page SHALL show the error and hide the list and detail.

#### Scenario: Filter counts

- **GIVEN** an active schedule, a paused schedule, a schedule whose last run failed and a done schedule
- **WHEN** the Schedule tool opens
- **THEN** the filters read `全部 4`, `啟用 1`, `暫停 1`, `失敗 1` and `結束 1`
- **AND** their accessible names are `全部 4`, `啟用中 1`, `已暫停 1`, `上次失敗 1` and `已結束 1`

#### Scenario: One row

- **GIVEN** the viewport is 1874 pixels wide
- **WHEN** the Schedule tool opens
- **THEN** all five filters are on the same row

#### Scenario: Paused failure counts as paused

- **GIVEN** a paused schedule whose `last_result` is `failed`
- **WHEN** the operator selects `失敗`
- **THEN** the schedule is not listed

#### Scenario: Empty filter

- **GIVEN** no paused schedule
- **WHEN** the operator selects `暫停`
- **THEN** the list shows `沒有「已暫停」的排程。`
