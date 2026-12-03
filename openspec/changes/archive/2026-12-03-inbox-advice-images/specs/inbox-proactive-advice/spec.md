## MODIFIED Requirements

### Requirement: Bounded analysis of captured text

Advice SHALL use the existing captured Inbox records and SHALL NOT expand capture whitelists or group mention eligibility. Every ten minutes, Advice SHALL select at most three chat/topic batches, with at most twenty previously unassigned inbound records from the previous twenty-four hours per batch that have non-empty text or a photo. It SHALL add at most twenty additional captured context records from the same chat/topic, including outbound records, and cap serialized input at 16000 Unicode characters. It SHALL preserve anchor messages, discard oldest extra context first, and explicitly mark truncated text. A chat no longer in the current whitelist SHALL NOT be analyzed or receive new Advice delivery. With no eligible input, Advice SHALL NOT invoke an analyzer. A later outbound message SHALL NOT alone exclude an inbound from Advice analysis.

A chat/topic that has a batch in pending_analysis or ready status SHALL NOT receive a new batch in that tick. The topic group of a chat/topic SHALL be its suggestions with status sent, not dismissed, not resolved, a non-null re-evaluation watermark, and a sent time within the twenty-four hours before the tick, limited to the five with the latest sent time. When a chat/topic has a non-empty topic group, batch selection SHALL NOT create a batch from its unassigned inbound records; those records SHALL be left for topic group re-evaluation. A chat/topic with neither a topic group nor an unsent batch SHALL be selected exactly as before.

#### Scenario: Analysis preserves discussion context

- **WHEN** a captured request has a subsequent operator reply in the same topic
- **THEN** the request remains eligible and the bounded context includes that reply when it falls within the context limits
- **AND** records from a different chat or topic are excluded

#### Scenario: Empty and old input is excluded

- **WHEN** a tick sees only attachments without text other than photos, whitespace-only text, already assigned records, or records older than twenty-four hours
- **THEN** no analyzer session opens

#### Scenario: First enable does not replay full history

- **WHEN** Advice is enabled for an Inbox with thirty days of records
- **THEN** only eligible inbound text from the previous twenty-four hours enters analysis

#### Scenario: Input and work remain bounded

- **WHEN** four chat/topic groups each contain thirty new text records and oversized context
- **THEN** the tick creates at most three batches with at most twenty new inputs each
- **AND** each analyzer input contains at most 16000 Unicode characters and explicit truncation markers where text is shortened
- **AND** remaining eligible records stay available for later ticks

#### Scenario: Retries share the tick budget

- **WHEN** two pending analysis batches are due and three new groups are eligible
- **THEN** the tick performs at most three analysis attempts, processing the two due batches before one new batch
- **AND** it attempts delivery of at most three ready batches

#### Scenario: Follow-up inbound joins the open suggestion

- **GIVEN** suggestion 20 for chat -100 topic 42 was sent two hours ago with re-evaluation watermark 500 and is neither dismissed nor resolved
- **WHEN** inbound message 505 with text arrives in chat -100 topic 42
- **THEN** the next tick creates no new batch for chat -100 topic 42

#### Scenario: Unsent batch holds its topic

- **GIVEN** batch 21 for chat -100 topic 42 is in ready status
- **WHEN** a new inbound text message arrives in chat -100 topic 42
- **THEN** the tick creates no new batch for chat -100 topic 42

#### Scenario: Stale open suggestion does not absorb new input

- **GIVEN** suggestion 20 for chat -100 topic 42 was sent thirty hours ago and is still open, and no other suggestion of that topic qualifies for the topic group
- **WHEN** inbound message 600 with text arrives in chat -100 topic 42
- **THEN** message 600 is eligible for a new batch

#### Scenario: Topic group holds unassigned inbound regardless of message id

- **GIVEN** suggestions 96 and 97 of chat 998298415 form its topic group and inbound message 1275777 is unassigned with an id below both watermarks
- **WHEN** a tick runs batch selection
- **THEN** no new batch is created from message 1275777



#### Scenario: Photo without text is eligible

- **WHEN** a tick sees an unassigned inbound photo record without text from the previous twenty-four hours
- **THEN** the record is selected into a batch

