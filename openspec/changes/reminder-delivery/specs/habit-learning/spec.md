## MODIFIED Requirements

### Requirement: Daily habit proposals

When `features.habit_learning` is true (default false), once per Taiwan day after 21:00 the system SHALL mark the day as run, expire the pending proposals of earlier days, and, when that day has analysable decision records, run an isolated analysis turn without tools that reads the day's analysable records (at most 50, newest kept, as untrusted data), the adopted habits numbered, and the proposals rejected in the last 30 days, and returns at most 5 proposals, each with a text of 1 to 60 characters, a reason, an optional source chat that appears in the day's records, and an optional number of an adopted habit it replaces. A `dismiss` or `restore` record is analysable only when its reason is `not_needed`; records with the reason `handled` or no reason SHALL be left out before the 50-record limit is applied, and the analysis SHALL describe a `not_needed` dismissal as the owner judging that the Advice needed no handling. All other recorded actions are analysable. Extra proposals SHALL be dropped, longer texts cut with a warning, an unknown chat treated as no chat, and an invalid replace number treated as a new habit; an unreadable result SHALL be logged and not retried. When at least one proposal remains, the system SHALL send one message to the home thread listing each proposal with its scope and reason, with buttons `✅ 採用 N` and `✖ 不要 N` per proposal, inside the reminder hours; outside them the proposals SHALL be stored and the message sent at the opening, as the shared reminder delivery says. Pending proposals without a message SHALL be sent whenever the hours are open, the feature is on and they were proposed less than 24 hours ago; after a failed send the system SHALL wait at least 10 minutes before it tries again, and proposals whose message was sent SHALL NOT be sent again while the app runs, even when the message could not be recorded. A day without analysable records SHALL send nothing.

#### Scenario: Proposals are sent at 21:00

- **GIVEN** the feature is on, the reminder hours include 21:01 and today has 6 decision records
- **WHEN** the inbox step runs at 21:01 Taiwan time and the analyzer returns 3 proposals
- **THEN** one home-thread message lists the 3 proposals with their scopes and reasons and 6 buttons
- **AND** a later step the same day does not run the analysis again

#### Scenario: Quiet day sends nothing

- **GIVEN** the feature is on and today has no decision records
- **WHEN** the step runs after 21:00
- **THEN** no analysis runs and no message is sent

#### Scenario: Handled dismissals are not analysed

- **GIVEN** the feature is on and today Advice 20 was marked `已處理`, Advice 21 was marked `不需要` and Advice 22 was added to todos
- **WHEN** the step runs after 21:00
- **THEN** the analysis input has the `不需要` record of Advice 21 and the todo record of Advice 22, and nothing about Advice 20

#### Scenario: Only handled dismissals is a quiet day

- **GIVEN** the feature is on and today's only records are three dismissals marked `已處理`
- **WHEN** the step runs after 21:00
- **THEN** no analysis runs and no message is sent

#### Scenario: Old dismissals are not analysed

- **GIVEN** a `dismiss` record from before reasons existed was made today
- **WHEN** the step runs after 21:00
- **THEN** that record is not in the analysis input

#### Scenario: Unanswered proposals expire the next day

- **GIVEN** proposal 7 from yesterday is still pending
- **WHEN** today's run starts
- **THEN** proposal 7 becomes expired and its buttons no longer act

#### Scenario: Failed send is tried again later

- **GIVEN** the reminder hours are open and sending the proposals fails at 21:01
- **WHEN** the step runs at 21:02 and at 21:12 and sending works again
- **THEN** nothing is sent at 21:02 and the message is sent once at 21:12
