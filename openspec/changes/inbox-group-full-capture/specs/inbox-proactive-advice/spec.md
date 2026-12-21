## ADDED Requirements

### Requirement: Unaddressed group messages are screened before analysis

An unaddressed group message is an inbound row with `group` true and no `to_owner`. While Advice is enabled and the Inbox is active, each Advice tick SHALL, before analysis, screen unaddressed group messages from the previous twenty-four hours that have non-empty text or a photo and no stored verdict. A tick SHALL run at most three screening turns; each turn SHALL take one chat/topic, the one whose oldest pending message is oldest, and at most twenty of its oldest pending messages, with at most ten earlier rows of the same chat/topic as context. The turn SHALL run in an isolated session of the inbox analysis agent that passes the analysis gate, with no MCP server, and SHALL be logged with run kind `advice_screen`. The prompt SHALL carry the owner block of the advice prompts and the messages, sanitized, inside the untrusted message block, and SHALL ask for a JSON array of `{"id","relevant"}`, relevant meaning the owner would want to know about it or act on it.

The system SHALL store one verdict per `(chat_id, message_id)` with the time it was judged, and SHALL delete verdicts older than forty-eight hours. A number the readable answer leaves out SHALL be stored as not relevant. An unreadable answer or a failed turn SHALL store nothing and SHALL NOT fail the tick. When the answers over the same first message are unreadable a third time in a running process, the batch SHALL be stored as not relevant and an error logged. A turn that ends without an answer (the agent cannot be opened, times out, is out of quota or is not connected) SHALL NOT count towards that, however often it happens: its messages stay pending until they are judged or leave the twenty-four hours. In the following ticks a chat/topic whose last turn ended without an answer SHALL be taken after the others that are due. With no screener configured, no unaddressed group message SHALL become an anchor.

#### Scenario: Relevant chatter becomes an anchor

- **GIVEN** group -100 is whitelisted and unaddressed message 800 `明天 demo 改成下午三點，Power 那組要準備` has no verdict
- **WHEN** a tick runs and the screening answers `[{"id":1,"relevant":true}]`
- **THEN** a verdict relevant is stored for message 800
- **AND** message 800 is selected as an anchor of a batch in the same tick

#### Scenario: Unrelated chatter is not analyzed

- **GIVEN** unaddressed message 801 `中午吃什麼` has no verdict
- **WHEN** the screening answers `[{"id":1,"relevant":false}]`
- **THEN** no batch has message 801 as an anchor and it is not screened again

#### Scenario: Screening is bounded

- **WHEN** four topics each hold thirty pending unaddressed messages
- **THEN** one tick runs three screening turns of at most twenty messages each
- **AND** the rest is screened in later ticks

#### Scenario: Agent outage loses no message

- **GIVEN** unaddressed message 802 is pending and the analysis agent is out of quota
- **WHEN** five ticks run and the agent answers `[{"id":1,"relevant":true}]` in the sixth
- **THEN** no verdict is stored in the first five ticks
- **AND** message 802 is stored as relevant in the sixth

#### Scenario: Unreadable answers give up after three

- **WHEN** the screening answers three times over the same first message with text that holds no JSON array
- **THEN** its batch is stored as not relevant after the third and an error is logged

#### Scenario: A failing topic does not hold back others

- **GIVEN** the turns of three topics ended without an answer in the last tick and a fourth topic is pending
- **WHEN** the next tick runs
- **THEN** the fourth topic is screened in that tick

#### Scenario: Addressed and direct messages are not screened

- **WHEN** a tick sees a group message that mentions the owner and a direct message
- **THEN** neither is screened and both stay eligible as before

### Requirement: Owner aliases mark group messages

The setting `inbox.owner_aliases` SHALL hold up to 10 names others call the owner, each 2 to 20 characters after trimming, de-duplicated case-insensitively; saving a value that breaks these limits SHALL be refused naming the offending entry. In a whitelisted group, a message from someone else whose text contains any alias, compared case-insensitively, and that neither mentions nor replies to the owner SHALL be stored with `to_owner` kind `alias` and the matched alias. The settings page SHALL show the field with a warning to list only distinctive names.

#### Scenario: Message naming the owner is marked

- **GIVEN** `inbox.owner_aliases` is `["Power"]` and group -100 is whitelisted
- **WHEN** someone else writes `power 那邊要重做 mock` in group -100 without mentioning or replying to the owner
- **THEN** the message is captured with `to_owner` `{"kind":"alias","alias":"Power"}`

#### Scenario: Too many aliases are refused

- **WHEN** the owner saves 11 aliases
- **THEN** the save is refused and the stored aliases are unchanged

## MODIFIED Requirements

### Requirement: Bounded analysis of captured text

Advice SHALL use the existing captured Inbox records and SHALL NOT expand capture whitelists. Every ten minutes, Advice SHALL select at most three chat/topic batches, with at most twenty previously unassigned inbound records from the previous twenty-four hours per batch that have non-empty text or a photo and that are either not unaddressed group messages or unaddressed group messages the screening judged relevant. An unaddressed group message that is not judged yet or was judged not relevant SHALL NOT be an anchor, SHALL NOT trigger or join a re-evaluation, and MAY appear only as context. It SHALL add at most twenty additional captured context records from the same chat/topic, including outbound records, and cap serialized input at 16000 Unicode characters. It SHALL preserve anchor messages, discard oldest extra context first, and explicitly mark truncated text. A chat no longer in the current whitelist SHALL NOT be analyzed or receive new Advice delivery. With no eligible input, Advice SHALL NOT invoke an analyzer. A later outbound message SHALL NOT alone exclude an inbound from Advice analysis.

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


#### Scenario: Unaddressed chatter is context only

- **GIVEN** group -100 holds unaddressed message 700 judged not relevant and message 701 that mentions the owner
- **WHEN** a tick runs batch selection
- **THEN** the batch of chat -100 has message 701 as its only anchor
- **AND** message 700 may appear in the snapshot as context

## REMOVED Requirements

### Requirement: Owner aliases widen group capture

**Reason**: Every whitelisted group message is captured now; an alias only marks the message.
**Migration**: Replaced by "Owner aliases mark group messages".
