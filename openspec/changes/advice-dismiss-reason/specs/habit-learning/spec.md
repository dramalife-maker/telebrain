## MODIFIED Requirements

### Requirement: Owner decisions on Advice are recorded

While the system runs, each of these owner actions on an Advice SHALL be recorded in the same transaction as the action, with the Advice id, the action and the time: dismiss (with its reason, `handled` or `not_needed`, when the dismissal carried one), restore (with the reason of the dismissal it undoes, when that dismissal carried one: the newest dismiss, restore or save-a-memory record of that Advice, when that record is a dismissal), change of kind (with the old and new kind), add to todos (with the todo reference), save a memory (with the memory id), a manual send that was sent (with the draft it started from and the sent text, each cut to 500 characters), and an answer to a question (with the question and answer, each cut to 300 characters). A dismissal without a reason, and every dismissal recorded before reasons existed, SHALL be treated as reason unknown. Automatic sends, closes by re-evaluation and closes by a linked todo SHALL NOT be recorded. Records older than 30 days SHALL be deleted by the existing cleanup.

#### Scenario: Dismiss is recorded

- **WHEN** the owner dismisses Advice 20
- **THEN** a `dismiss` record for Advice 20 with the current time exists

#### Scenario: Dismiss records its reason

- **WHEN** the owner marks Advice 20 as `已處理`
- **THEN** the `dismiss` record for Advice 20 carries the reason `handled`

#### Scenario: Restore carries the reason it undoes

- **GIVEN** Advice 20 was marked `不需要`
- **WHEN** the owner restores Advice 20
- **THEN** the `restore` record for Advice 20 carries the reason `not_needed`

#### Scenario: Restore after a memory has no reason

- **GIVEN** Advice 20 was marked `不需要`, restored, and a memory was then saved from it, which dismissed it again
- **WHEN** the owner restores Advice 20
- **THEN** the second `restore` record for Advice 20 has no reason

#### Scenario: Dismiss without a reason

- **WHEN** Advice 20 is dismissed by a request that carries no reason
- **THEN** the `dismiss` record for Advice 20 has no reason

#### Scenario: Automatic actions are not recorded

- **WHEN** an automatic question is sent for Advice 20 and a re-evaluation resolves it
- **THEN** no decision record is written for Advice 20

### Requirement: Daily habit proposals

When `features.habit_learning` is true (default false), once per Taiwan day after 21:00 the system SHALL mark the day as run, expire the pending proposals of earlier days, and, when that day has analysable decision records, run an isolated analysis turn without tools that reads the day's analysable records (at most 50, newest kept, as untrusted data), the adopted habits numbered, and the proposals rejected in the last 30 days, and returns at most 5 proposals, each with a text of 1 to 60 characters, a reason, an optional source chat that appears in the day's records, and an optional number of an adopted habit it replaces. A `dismiss` or `restore` record is analysable only when its reason is `not_needed`; records with the reason `handled` or no reason SHALL be left out before the 50-record limit is applied, and the analysis SHALL describe a `not_needed` dismissal as the owner judging that the Advice needed no handling. All other recorded actions are analysable. Extra proposals SHALL be dropped, longer texts cut with a warning, an unknown chat treated as no chat, and an invalid replace number treated as a new habit; an unreadable result SHALL be logged and not retried. When at least one proposal remains, the system SHALL send one message to the home thread listing each proposal with its scope and reason, with buttons `✅ 採用 N` and `✖ 不要 N` per proposal. A day without analysable records SHALL send nothing.

#### Scenario: Proposals are sent at 21:00

- **GIVEN** the feature is on and today has 6 decision records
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
