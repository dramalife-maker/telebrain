# go-console-apis Specification

## Purpose

Requires the Go reimplementation's console calendar, changelog, model catalog, brain information and port check APIs to behave like the Rust implementation, as verified by the eleventh contract test batch.

## Requirements

### Requirement: Readers wait for in-flight advice delivery

Every path that reads advice which may have just been delivered — including `GET /api/inbox`, advice button callbacks and reply target resolution — SHALL wait for any in-flight delivery to finish recording before reading, so that an advice whose Telegram notification has been sent is never missing because its sent state has not been recorded yet.

#### Scenario: Listing during delivery

- **GIVEN** an advice delivery that has sent its Telegram notification and is blocked before recording success
- **WHEN** a client calls `GET /api/inbox`
- **THEN** the response is returned only after the delivery is recorded, and it includes the advice

---
### Requirement: Console API parity

The Go implementation SHALL serve `/api/calendar`, `/api/changelog`, `/api/models`, `/api/models/toggle`, `/api/brain` and `/settings/api/check-port` with the same paths, query parameters, JSON shapes, status codes and texts as the Rust implementation.

#### Scenario: Console API contract tests

- **WHEN** `Test_Calendar_API_TodosSchedulesAndLimits`, `Test_Calendar_WeekdaySchedule_SkipsWeekend`, `Test_Changelog_API_ParsedReleases`, `Test_Models_API_ListAndToggle`, `Test_Brain_API_SourceConfigThenSession` and `Test_CheckPort_OccupiedFreeAndBound` run against the Go executable
- **THEN** they pass
