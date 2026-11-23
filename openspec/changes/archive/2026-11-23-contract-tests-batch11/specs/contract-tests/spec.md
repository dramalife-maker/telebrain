## ADDED Requirements

### Requirement: Eleventh scenario batch for console APIs, drafts, suggestions and kiro

The suite SHALL include tests that pass against the Rust executable, run twice, for the Requirements and routes listed in the `contract-tests-batch11` proposal: the `daily-planning` calendar and active agent work APIs and any uncovered todo API scenarios, the `console-changelog` API, the `profile-model-catalog` model list and toggle APIs, the `/api/brain` route and `brain-briefing-settings`, `/settings/api/check-port`, schedule draft from a sentence, AI-suggested connector settings, and the `kiro-acp-brain` Requirements that do not need a real Kiro CLI. Each test SHALL name the capability and Requirement or route it verifies. Agent-dependent scenarios SHALL use scripted fake agent answers. Tests SHALL NOT depend on the wall-clock time of day. The first to tenth batches SHALL keep passing against the Rust executable.

#### Scenario: Calendar API

- **GIVEN** todos and schedules within a requested month
- **WHEN** a client calls `GET /api/calendar` for that month
- **THEN** the response contains the entries with the fields defined by `daily-planning`

#### Scenario: Schedule draft from a sentence

- **GIVEN** a fake agent scripted to extract a daily 09:00 static schedule
- **WHEN** a client posts the sentence to `/api/schedules/draft`
- **THEN** the response contains the draft fields and no schedule is stored

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to eleventh batch test passes both times
