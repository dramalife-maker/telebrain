## ADDED Requirements

### Requirement: Unaddressed group messages are context only

An unaddressed group message is an inbound row with `group` true and no `to_owner`. Advice SHALL NOT analyze an unaddressed group message on its own: it SHALL NOT be an anchor, SHALL NOT trigger or join a re-evaluation, and MAY appear only as context of an analysis or re-evaluation. No turn SHALL judge unaddressed group messages before analysis.

An inbound group message addressed to the owner SHALL take in, as if they were addressed to the owner: the message it replies to, when that is an unaddressed inbound message of the same chat; and the latest five unaddressed messages of the same sender (by Telegram user id when both rows have one, else by sender name) in the same chat/topic sent within ten minutes before it and with a lower message id. A message taken in SHALL be eligible as an anchor and as a re-evaluation trigger while the addressed message is in the twenty-four hour window, and its snapshot and re-evaluation line SHALL carry the mark `（同一人接著點名你）`, which the owner block of the prompts SHALL explain. The mark SHALL NOT be stored in the chat log.

#### Scenario: Unaddressed message alone is not analyzed

- **GIVEN** group -100 is whitelisted and unaddressed message 801 `明天 demo 改成下午三點` is the only new message
- **WHEN** a tick runs
- **THEN** no analyzer session opens and no batch is created

#### Scenario: Message before a bare mention is taken in

- **GIVEN** bob writes `報價單第 1 點要改` and four more messages in group -100 within ten minutes, amy writes in between, and bob then sends `@power` alone
- **WHEN** a tick runs batch selection
- **THEN** the batch owns bob's five messages and `@power`, not amy's
- **AND** the snapshot marks bob's five messages `（同一人接著點名你）`

#### Scenario: Replied message is taken in

- **GIVEN** amy asked `這個 API 下週能上嗎` an hour ago and bob replies to it with `@power 這要你決定`
- **WHEN** a tick runs batch selection
- **THEN** the batch owns both messages

#### Scenario: Chatter does not wake a delivered suggestion

- **GIVEN** a suggestion of chat -100 was just delivered
- **WHEN** an unaddressed message that no addressed message takes in arrives in the same topic
- **THEN** no re-evaluation runs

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

Advice SHALL use the existing captured Inbox records and SHALL NOT expand capture whitelists. Every ten minutes, Advice SHALL select at most three chat/topic batches, with at most twenty previously unassigned inbound records from the previous twenty-four hours per batch that have non-empty text or a photo and that are not unaddressed group messages, unless an addressed message takes them in (see "Unaddressed group messages are context only"). It SHALL add at most twenty additional captured context records from the same chat/topic, including outbound records, and cap serialized input at 16000 Unicode characters. It SHALL preserve anchor messages, discard oldest extra context first, and explicitly mark truncated text. A chat no longer in the current whitelist SHALL NOT be analyzed or receive new Advice delivery. With no eligible input, Advice SHALL NOT invoke an analyzer. A later outbound message SHALL NOT alone exclude an inbound from Advice analysis.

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

- **GIVEN** group -100 holds unaddressed message 700 from amy and message 701 from bob that mentions the owner
- **WHEN** a tick runs batch selection
- **THEN** the batch of chat -100 has message 701 as its only anchor
- **AND** message 700 may appear in the snapshot as context

## REMOVED Requirements

### Requirement: Owner aliases widen group capture

**Reason**: Every whitelisted group message is captured now; an alias only marks the message.
**Migration**: Replaced by "Owner aliases mark group messages".
