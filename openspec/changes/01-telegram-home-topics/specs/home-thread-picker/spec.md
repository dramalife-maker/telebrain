## MODIFIED Requirements

### Requirement: Home topic list API

`GET /settings/api/chat/home-threads` SHALL return the recorded topics of the home group, most recently seen first, each with `thread_id`, `name` (null when unknown) and `last_seen_at`, followed by the topics of the home group that have a session record and were not recorded, with `name` and `last_seen_at` null. Topics that telebrain created as home topics, the retired ones too, SHALL be left out. The General conversation SHALL be represented by `thread_id` null. When `chat.group_id` is not set the response SHALL be an empty list.

#### Scenario: Recorded and session topics

- **GIVEN** topic `99` named `報價` was recorded and the home group has a session record for topic `42`
- **WHEN** the console requests the list
- **THEN** the list is topic `99` with name `報價`, then topic `42` with name null

#### Scenario: Home topics are not offered

- **GIVEN** topic `312` is the home topic `工作室回報` and topic `99` is one the owner opened
- **WHEN** the owner has written in both and the console requests the list
- **THEN** the list has topic `99` and not topic `312`
