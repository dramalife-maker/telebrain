## MODIFIED Requirements

### Requirement: Todo planned start

A todo MAY have `start_at` in the same formats as `due_at` (`YYYY-MM-DD` or `YYYY-MM-DD HH:MM` of a real date). When a request explicitly sets `start_at` and `due_at` is also set, `start_at` SHALL NOT be later than `due_at`; when either has no time, the comparison SHALL use dates only. When a todo's status changes to `doing` from another status through any path and its resulting `start_at` is empty or later than the current instant (a start without a time counts as 00:00 of its date), the system SHALL set `start_at` to the current local time formatted `YYYY-MM-DD HH:MM` in `scheduler.timezone`, replacing the planned start; this automatic value SHALL NOT be rejected for being later than `due_at`. A todo whose `start_at` is not later than the current instant SHALL keep it when it changes to `doing`, and changing a todo away from `doing` SHALL keep its `start_at`. `start_at` SHALL NOT change whether or where a todo is listed in todo lists; the calendar places todos by their start as its own requirements say.

#### Scenario: Start after due is rejected

- **WHEN** a todo is saved with `start_at` `2026-11-20` and `due_at` `2026-11-18`
- **THEN** the save is rejected

#### Scenario: Same day with times

- **WHEN** a todo is saved with `start_at` `2026-11-20 14:00` and `due_at` `2026-11-20`
- **THEN** the save is accepted

#### Scenario: Starting fills an empty start

- **GIVEN** `scheduler.timezone` is `Asia/Taipei`, the current instant is `2026-11-18T02:30:00Z`, and an open todo without `start_at`
- **WHEN** it changes to `doing`
- **THEN** its `start_at` is `2026-11-18 10:30`

#### Scenario: Existing start is kept

- **GIVEN** an open todo with `start_at` `2026-11-10`
- **WHEN** it changes to `doing` on `2026-11-18`
- **THEN** its `start_at` is still `2026-11-10`

#### Scenario: Starting early replaces a later planned start

- **GIVEN** `scheduler.timezone` is `Asia/Taipei`, the current instant is `2026-12-16T01:00:00Z`, and open todos A with `start_at` `2026-12-18` and B with `start_at` `2026-12-16 14:00`
- **WHEN** both change to `doing`
- **THEN** the `start_at` of both is `2026-12-16 09:00`

#### Scenario: Start of today without time is kept

- **GIVEN** the current local time is `2026-12-16 09:00` and an open todo with `start_at` `2026-12-16`
- **WHEN** it changes to `doing`
- **THEN** its `start_at` is still `2026-12-16`

#### Scenario: Overdue todo is still filled

- **GIVEN** an open todo with `due_at` `2026-11-01` and no `start_at`, on `2026-11-18`
- **WHEN** it changes to `doing`
- **THEN** the status change succeeds and `start_at` is set to the current local time

#### Scenario: Reopening keeps the start

- **GIVEN** a doing todo with `start_at` `2026-11-18 10:30`
- **WHEN** it changes to `open`
- **THEN** its `start_at` is still `2026-11-18 10:30`

#### Scenario: Doing todo keeps a later start until it starts again

- **GIVEN** a todo already `doing` with `start_at` `2026-12-20`, stored before this rule
- **WHEN** its title is edited
- **THEN** its `start_at` is still `2026-12-20`
