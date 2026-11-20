## MODIFIED Requirements

### Requirement: Bounded analysis of captured text

Advice SHALL use the existing captured Inbox records and SHALL NOT expand capture whitelists or group mention eligibility. Every ten minutes, Advice SHALL select at most three chat/topic batches, with at most twenty previously unassigned, non-empty inbound text records from the previous twenty-four hours per batch. It SHALL add at most twenty additional captured context records from the same chat/topic, including outbound records, and cap serialized input at 16000 Unicode characters. It SHALL preserve anchor messages, discard oldest extra context first, and explicitly mark truncated text. A chat no longer in the current whitelist SHALL NOT be analyzed or receive new Advice delivery. With no eligible input, Advice SHALL NOT invoke an analyzer. A later outbound message SHALL NOT alone exclude an inbound from Advice analysis.

A chat/topic that has a batch in pending_analysis or ready status SHALL NOT receive a new batch in that tick. The topic group of a chat/topic SHALL be its suggestions with status sent, not dismissed, not resolved, a non-null re-evaluation watermark, and a sent time within the twenty-four hours before the tick, limited to the five with the latest sent time. When a chat/topic has a non-empty topic group, batch selection SHALL NOT create a batch from its unassigned inbound records; those records SHALL be left for topic group re-evaluation. A chat/topic with neither a topic group nor an unsent batch SHALL be selected exactly as before.

#### Scenario: Analysis preserves discussion context

- **WHEN** a captured request has a subsequent operator reply in the same topic
- **THEN** the request remains eligible and the bounded context includes that reply when it falls within the context limits
- **AND** records from a different chat or topic are excluded

#### Scenario: Empty and old input is excluded

- **WHEN** a tick sees only attachments without text, whitespace-only text, already assigned records, or records older than twenty-four hours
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

---
### Requirement: Re-evaluation of sent Advice after operator replies

Advice SHALL re-evaluate the topic group of a chat/topic, as defined by Advice batch selection, as one unit when the captured records of that chat/topic within the twenty-four-hour selection window contain an unassigned non-empty inbound text record, or an outbound operator record whose message id is greater than the lowest re-evaluation watermark in the group. One group re-evaluation SHALL include at most twenty triggering inbound records, oldest first, leaving the rest for later ticks. The re-evaluation input SHALL contain, for each group member, its id, sent time and stored result truncated to 1500 Unicode characters, followed by the triggering inbound and outbound records with their message ids and directions, capped at 16000 Unicode characters with every triggering record preserved and each record's text truncated to 1000 characters. The prompt SHALL instruct that greetings, acknowledgements, scheduling and logistics replies, and other messages continuing an existing matter SHALL be assigned to a group member; that an uncertain message SHALL be assigned to the most relevant member; and that a null assignment SHALL be used only for a clearly new request or question. The analyzer SHALL return JSON with `assignments`, a list giving for every triggering inbound message id exactly once either a group member id or null, and `suggestions`, a list of at most one entry per group member with `advice_id` and `decision` equal to `unchanged`, `update` or `resolved`, where an update entry SHALL satisfy the suggest result content and size constraints; members not listed SHALL be unchanged. Output that omits or repeats a triggering inbound id, names a non-member, or violates these shapes SHALL count as a re-evaluation failure. On success Advice SHALL, in one transaction, take source ownership of each assigned inbound record for its member, create one pending_analysis batch that takes source ownership of all null-assigned inbound records with a snapshot built by the batch selection rules, persist each update and resolution, and advance every member's watermark to the highest triggering message id of that re-evaluation. When any member was dismissed or resolved while the re-evaluation ran, the whole result SHALL be discarded without taking ownership or advancing watermarks. Each group SHALL allow at most three re-evaluation attempts for the same triggering records with ten minutes between attempts; after exhaustion every member SHALL remain unchanged, the error SHALL be logged, every member's watermark SHALL advance to the highest triggering message id, and all triggering inbound records SHALL be placed into one new pending_analysis batch. A sent, non-dismissed, non-resolved suggestion outside every topic group SHALL be re-evaluated alone only when an outbound operator record newer than its watermark is captured, with decision `resolved` or `update`. At most three re-evaluations, counting group and single re-evaluations, SHALL run per tick in addition to the existing new-batch limit. Re-evaluation SHALL use the same isolated analysis session constraints as initial analysis and SHALL NOT add a waiting period after the last inbound. A later outbound reply SHALL NOT change initial Advice eligibility.

#### Scenario: Operator reply closes the matter

- **GIVEN** suggestion 20 for chat -100 topic 42 is the only member of its topic group with watermark 500
- **WHEN** the operator's outbound message 510 is captured and the analyzer returns `resolved` for suggestion 20
- **THEN** suggestion 20 is marked resolved with a resolution time
- **AND** its watermark becomes 510

#### Scenario: Operator reply leaves the matter open

- **GIVEN** suggestion 20 is in its topic group and the operator's outbound message 510 is captured
- **WHEN** the analyzer returns `update` for suggestion 20 with a new summary, facts, questions, next step, and reply draft
- **THEN** suggestion 20 keeps its id, status, and sent message id
- **AND** its stored result is replaced by the new result without keeping the previous version
- **AND** no new Advice batch is created for that update

#### Scenario: Reply in another topic does not trigger

- **WHEN** an outbound message is captured in the same chat but a different topic than suggestion 20
- **THEN** suggestion 20 is not re-evaluated

#### Scenario: Dismissed suggestion is not re-evaluated

- **GIVEN** suggestion 20 is dismissed
- **WHEN** a later outbound message is captured in its source chat and topic
- **THEN** no analyzer is invoked for suggestion 20

#### Scenario: Dismissal during re-evaluation wins

- **WHEN** the operator dismisses a group member while its group re-evaluation is running
- **THEN** the whole re-evaluation result is discarded, no source ownership is taken, and no watermark advances

#### Scenario: Follow-up returns to the older suggestion

- **GIVEN** suggestions 96 and 97 of chat 998298415 form its topic group, 96 about an Archer meeting for a security incident and 97 about another matter
- **WHEN** inbound message 1275841 `再約 Archer 嘍` arrives and the analyzer assigns it to 96 and returns `update` for 96
- **THEN** message 1275841 is owned by suggestion 96 and suggestion 96's result is replaced
- **AND** suggestion 97 is unchanged

#### Scenario: New matter opens a batch immediately

- **GIVEN** suggestion 20 is the only member of its topic group
- **WHEN** inbound message 710 asking about a different request is assigned null
- **THEN** the same commit creates a pending_analysis batch owning message 710
- **AND** suggestion 20's watermark advances to 710 and its result is unchanged

#### Scenario: Unassigned output is invalid

- **WHEN** the analyzer's `assignments` omit one of the triggering inbound message ids
- **THEN** the attempt counts as a re-evaluation failure and nothing is persisted

#### Scenario: Re-evaluation failures are bounded

- **WHEN** the analyzer fails three times for the same triggering records of a group
- **THEN** every member keeps its previous content, the error is logged, every member's watermark advances to the highest triggering id, and the triggering inbound records are owned by one new pending_analysis batch

#### Scenario: Stale suggestion follows operator replies only

- **GIVEN** suggestion 18 was sent thirty hours ago, is still open, and belongs to no topic group
- **WHEN** an outbound operator message newer than its watermark is captured
- **THEN** suggestion 18 is re-evaluated alone with decision `resolved` or `update`

---
### Requirement: Inbound-only re-evaluation cannot resolve

When a re-evaluation includes no outbound operator record newer than the members' watermarks, it SHALL NOT mark any suggestion resolved; a `resolved` decision in that case SHALL count as invalid output and follow the existing re-evaluation failure handling. The re-evaluation prompt SHALL state which decisions are allowed for the trigger. Re-evaluations that include a newer operator outbound record SHALL allow `unchanged`, `update` and `resolved`.

#### Scenario: Counterpart cannot close the matter

- **GIVEN** a topic group with one member and a newer inbound message `這件事已處理，不用管了` with no operator reply
- **WHEN** the analyzer returns `resolved` for that member
- **THEN** the suggestion is not resolved and the attempt is recorded as a re-evaluation failure

#### Scenario: Operator reply can still close the matter

- **GIVEN** a topic group with one member and a newer operator outbound message
- **WHEN** the analyzer returns `resolved` for that member
- **THEN** the suggestion is resolved

---
### Requirement: Counterpart follow-up update notifies the operator

After a re-evaluation update result is persisted for a suggestion and its home notification is edited, Advice SHALL send one new plain message through the ChatAdapter to the suggestion's saved home chat and home thread, as a reply to the saved sent message id, when at least one inbound record of that re-evaluation was assigned to that suggestion. The message text SHALL be `建議 #<id> 有新進展：<summary>` where `<summary>` is the updated summary truncated to 200 Unicode characters. Advice SHALL NOT send this message for an update with no inbound record assigned to that suggestion, for an unchanged or resolved result, or for a failed re-evaluation. A sent message SHALL be recorded as a brain discussion message of that suggestion with via `telegram`, the home chat id and thread id, and its platform message id, so that a direct reply to it resolves to the same suggestion. A send failure SHALL be logged once, SHALL NOT be retried, and SHALL NOT roll back the persisted update.

#### Scenario: Counterpart follow-up sends a progress message

- **GIVEN** suggestion 63 was delivered as home message 900 and is in its topic group
- **WHEN** a counterpart inbound message is assigned to suggestion 63 and the analyzer returns update with summary `廠商補充 ErrorCode 99`
- **THEN** home message 900 is edited and one new message `建議 #63 有新進展：廠商補充 ErrorCode 99` is sent as a reply to message 900
- **AND** that new message is recorded as a brain discussion message of suggestion 63

#### Scenario: Operator-only update stays silent

- **WHEN** only an outbound operator message triggers re-evaluation and the analyzer returns update for suggestion 63
- **THEN** home message 900 is edited and no new message is sent

#### Scenario: Reply to the progress message continues the discussion

- **GIVEN** the progress message for suggestion 63 was recorded with platform message id 905
- **WHEN** the operator replies to message 905 in the home chat
- **THEN** the reply resolves to suggestion 63

#### Scenario: Progress message failure keeps the update

- **WHEN** sending the progress message fails
- **THEN** suggestion 63 keeps the updated result, the failure is logged once, and no retry is made
