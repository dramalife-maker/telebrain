## ADDED Requirements

### Requirement: Default interest feed schedule

Once the main chat destination is configured, the system SHALL create, a single time, a recurring agent schedule titled `興趣動態` that runs daily at 08:30 Taiwan time, sends to the main chat, and asks the agent to read the owner's interests from long-term memory, find one important update from the last 24 hours for each of 3 to 5 topics via web search, write one line per item with a source link grouped by topic in a clear, direct, skimmable tone without exaggeration or clickbait, and reply `今天沒有值得看的動態` when nothing is worth reading. The check SHALL run after startup and after settings are applied, and the setting `state.schedule_interest_feed_seeded` SHALL record that the schedule was created; once true the schedule SHALL NOT be created again, even after the owner pauses or deletes it. A failed creation SHALL be logged and retried at the next check.

#### Scenario: Created once after setup

- **GIVEN** `state.schedule_interest_feed_seeded` is false and the main chat destination is configured
- **WHEN** telebrain finishes starting
- **THEN** one active schedule `興趣動態` with cron `30 8 * * *` exists and the setting becomes true

#### Scenario: Deleted schedule is not recreated

- **GIVEN** the setting is true and the owner deleted the `興趣動態` schedule
- **WHEN** telebrain restarts or settings are applied
- **THEN** no schedule is created

#### Scenario: No destination yet

- **GIVEN** first-run setup is not finished
- **WHEN** telebrain starts
- **THEN** no schedule is created and the setting stays false
