## ADDED Requirements

### Requirement: Schedule draft prompt explains one-time times and standalone instructions

The prompt that turns one sentence into a schedule draft SHALL state that a recurring schedule has `is_recurring` true and a five-field cron in `cron`, and that a one-time schedule has `is_recurring` false and its local time as `YYYY-MM-DD HH:MM` in `cron`, and SHALL show one output example of each. It SHALL state that an agent schedule's instruction runs later without this conversation and with nobody to ask, so it must say what to do, where to look and what to send, without words that need the conversation to be understood.

#### Scenario: One-time schedule puts its time in cron

- **WHEN** the draft prompt is built for a sentence
- **THEN** it says a one-time schedule has `is_recurring` false and its local time in `cron`, and shows a recurring and a one-time output example

#### Scenario: Agent instruction stands alone

- **WHEN** the draft prompt is built for a sentence
- **THEN** it says an agent instruction runs later without this conversation and must be a complete instruction

### Requirement: Scheduled run prompt states its format once

The prompt of an agent schedule run SHALL state once that the whole text must not be wrapped in a code fence while code blocks inside the content are allowed, and SHALL ask for the conclusion on the first line, which is all a notification preview shows, and for a short message, unless the schedule's own instruction asks for another format.

#### Scenario: Scheduled run prompt states its format once

- **WHEN** an agent schedule fires
- **THEN** its prompt holds the code fence rule once and asks for the conclusion on the first line and a short message unless the instruction asks otherwise
