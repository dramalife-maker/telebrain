## MODIFIED Requirements

### Requirement: Bounded retries and expiry

Analysis and delivery SHALL each have at most three attempts per batch, with ten minutes before a retry. Busy main sessions SHALL defer delivery without consuming an attempt. Successful analysis SHALL persist its output and ready state atomically. Exhausted retries SHALL mark the batch failed and record the error in logs or audit without sending an additional error notification. Unsent batches older than twenty-four hours SHALL expire. A changed home destination or a source chat removed from its whitelist SHALL expire undelivered batches rather than reroute or deliver them. Terminal batches and source ownership SHALL be retained until thirty days after the last update of the batch (`updated_at`) and then pruned together. Recording a new discussion message of a batch SHALL set its `updated_at` to the time of that message in the same transaction; a duplicate message that records nothing SHALL NOT change it. Advice SHALL NOT guarantee exactly-once platform delivery across a crash between sending and recording its result.

#### Scenario: Busy session does not consume retries

- **WHEN** a ready suggestion encounters a busy main session on three ticks
- **THEN** it remains ready with the same delivery attempt count

#### Scenario: Delivery exhaustion does not repeat analysis

- **WHEN** delivery fails three times after successful analysis
- **THEN** the batch becomes failed with three delivery attempts and the error is logged
- **AND** the stored analysis is not regenerated

#### Scenario: Persisting sent state repeatedly fails

- **WHEN** external delivery succeeds but the sent-state database update fails on successive ticks
- **THEN** each external attempt SHALL have been reserved in persistent state before delivery
- **AND** no more than three external attempts SHALL occur before the batch becomes failed
- **AND** an attempt reservation failure SHALL prevent external delivery entirely
- **AND** a Busy outcome SHALL release its reservation without consuming an attempt

#### Scenario: Persisting analysis results repeatedly fails

- **WHEN** the analyzer returns skip but the ignored-state update repeatedly fails
- **THEN** each analyzer call SHALL have consumed a persistent analysis attempt before the call
- **AND** no more than three analyzer calls SHALL occur for that batch, including across restarts

#### Scenario: Old or misrouted suggestion is suppressed

- **WHEN** an unsent batch is older than twenty-four hours, its captured home destination differs from current settings, or its source chat is no longer whitelisted
- **THEN** it becomes expired without sending a notification

#### Scenario: Terminal retention prevents old replay

- **WHEN** terminal batches last updated more than thirty days ago are pruned
- **THEN** their source ownership is pruned in the same operation
- **AND** those source messages remain ineligible because they exceed the twenty-four-hour selection window

#### Scenario: Recent discussion keeps an old advice

- **GIVEN** a sent advice created forty days ago whose newest discussion message was recorded three days ago
- **WHEN** the pruning runs
- **THEN** the advice, its source ownership and its discussion are kept

#### Scenario: Idle advice is pruned by last update

- **GIVEN** a sent advice created forty days ago whose last update, including discussion messages, was thirty-one days ago
- **WHEN** the pruning runs
- **THEN** the advice is pruned together with its source ownership and discussion

#### Scenario: Duplicate message does not refresh

- **GIVEN** a discussion message already recorded for an advice
- **WHEN** the same message is recorded again and nothing is added
- **THEN** the `updated_at` of the advice is unchanged
