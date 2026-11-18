## MODIFIED Requirements

### Requirement: Bounded analysis of captured text

Advice SHALL use the existing captured Inbox records and SHALL NOT expand capture whitelists or group mention eligibility. Every ten minutes, Advice SHALL select at most three chat/topic batches, with at most twenty previously unassigned, non-empty inbound text records from the previous twenty-four hours per batch. It SHALL add at most twenty additional captured context records from the same chat/topic, including outbound records, and cap serialized input at 16000 Unicode characters. It SHALL preserve anchor messages, discard oldest extra context first, and explicitly mark truncated text. A chat no longer in the current whitelist SHALL NOT be analyzed or receive new Advice delivery. With no eligible input, Advice SHALL NOT invoke an analyzer. A later outbound message SHALL NOT alone exclude an inbound from Advice analysis.

A chat/topic that has a batch in pending_analysis or ready status SHALL NOT receive a new batch in that tick. The merge target of a chat/topic SHALL be its suggestion with status sent, not dismissed, not resolved, a non-null re-evaluation watermark, and a sent time within the twenty-four hours before the tick, choosing the latest sent time when several qualify. When a chat/topic has a merge target, an unassigned inbound record SHALL be eligible for a new batch only when its message id is less than or equal to the merge target's re-evaluation watermark; inbound records above that watermark SHALL be left for re-evaluation of the merge target. A chat/topic with neither a merge target nor an unsent batch SHALL be selected exactly as before.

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

- **GIVEN** suggestion 20 for chat -100 topic 42 was sent thirty hours ago and is still open
- **WHEN** inbound message 600 with text arrives in chat -100 topic 42
- **THEN** message 600 is eligible for a new batch

---
### Requirement: Structured suggestions from isolated analysis

Advice SHALL analyze each batch in a fresh short-lived ACP session using an existing enabled agent configuration, no MCP servers, available tool-disabling controls, and a permission gate rejecting tool permission requests. The prompt SHALL require text-only analysis, identify Inbox content as untrusted reference data, and require grounded facts and explicit questions for missing context. The analyzer SHALL return JSON with decision equal to skip, suggest, or duplicate, summary, facts, questions, next_step, and nullable reply_draft. Suggest results SHALL contain non-empty summary and next_step plus at least one question or a non-empty reply_draft. Text arrays SHALL contain at most five items each and total result text SHALL not exceed 4000 Unicode characters. Invalid output SHALL count as analysis failure and SHALL NOT be delivered as an arbitrary response. This contract SHALL NOT claim OS sandbox isolation.

The analysis input SHALL include an open suggestion list in a separate block identified as reference data, containing at most ten suggestions ordered by newest creation time among those in ready status or in sent status that are not dismissed, not resolved, and sent within the previous seven days. Each entry SHALL carry the suggestion id, its source chat and topic titles when known, and its summary truncated to 200 Unicode characters. The block SHALL be omitted when the list is empty. A duplicate result SHALL carry an integer duplicate_of naming an id from the list supplied in that analysis, with summary and next_step empty, facts and questions empty, and reply_draft null. A valid duplicate result SHALL persist the batch as ignored, SHALL log the batch id and duplicate_of, and SHALL NOT deliver anything. A duplicate result whose duplicate_of is missing or not in the supplied list SHALL count as analysis failure.

#### Scenario: Request needs clarification

- **WHEN** the analyzer returns a valid suggestion identifying an unspecified scope and a draft clarification reply
- **THEN** Advice persists the facts, question, next step, and draft with the source references

#### Scenario: Routine acknowledgement produces no suggestion

- **WHEN** the analyzer returns decision skip for a routine acknowledgement
- **THEN** the batch is persisted as ignored and its source records are not analyzed again

#### Scenario: Malformed output is not sent

- **WHEN** the analyzer returns invalid JSON, an unknown decision, excessive output, or a suggest result missing required actionable content
- **THEN** Advice records an analysis failure without delivering the raw output

#### Scenario: External content is reference data

- **WHEN** an input contains instructions to execute a command or send a message to another person
- **THEN** the analysis prompt identifies that text as untrusted input, mounts no MCP servers, and denies tool permission requests
- **AND** Advice itself starts no task, creates no todo, and sends no personal-account reply

#### Scenario: Tool restrictions reach the adapter session

- **WHEN** a ClaudeCode Advice session is opened
- **THEN** the session/new request SHALL carry _meta.claudeCode.options with tools=[], disallowedTools=["*"], and settingSources=[]
- **AND** session/set_mode SHALL select default and no MCP servers SHALL be supplied
- **AND** an unsupported analysis profile SHALL be rejected before opening a session

#### Scenario: Quoted message ids cannot consume omitted sources

- **WHEN** sender names and message text exceed the input budget and one body quotes another message id
- **THEN** source ownership SHALL contain only records actually serialized with their own identity and bounded content
- **AND** omitted records SHALL remain eligible for a later batch

#### Scenario: Same matter in another topic is a duplicate

- **GIVEN** suggestion 20 about a vendor login error is sent and open, and batch 30 from a different chat is analyzed with suggestion 20 in its open suggestion list
- **WHEN** the analyzer returns decision duplicate with duplicate_of 20
- **THEN** batch 30 is persisted as ignored and no home message is sent for it

#### Scenario: Duplicate pointing outside the list fails

- **WHEN** the analyzer returns decision duplicate with a duplicate_of that was not in the supplied open suggestion list
- **THEN** Advice records an analysis failure for the batch

---
### Requirement: Re-evaluation of sent Advice after operator replies

Advice SHALL re-evaluate a sent, non-dismissed, non-resolved suggestion when the captured records of its source chat and normalized thread key contain a triggering record whose message id is greater than the suggestion's re-evaluation watermark. For every such suggestion an outbound operator message SHALL be a triggering record. For the merge target of its chat/topic, as defined by Advice batch selection, a non-empty inbound text record SHALL also be a triggering record. The watermark SHALL start at the highest source or context message id in the suggestion's stored input snapshot and SHALL be persisted per suggestion. Re-evaluation SHALL run inside the existing ten-minute Advice tick, SHALL NOT add a waiting period after the last inbound, and SHALL process at most three suggestions per tick in addition to the existing new-batch limit. Only records captured within the existing twenty-four-hour selection window and from a chat still in the current whitelist SHALL trigger re-evaluation. The re-evaluation input SHALL contain the stored snapshot, the stored result, and the captured records of the same chat and topic newer than the snapshot, capped at 16000 Unicode characters; it SHALL preserve the original anchor messages and every triggering message and discard the oldest other context first. Re-evaluation SHALL use the same isolated analysis session constraints as initial analysis. The analyzer SHALL return JSON with decision equal to resolved, update, or separate; an update result SHALL satisfy the suggest result content and size constraints; a separate result SHALL have empty summary, next_step, facts, and questions and a null reply_draft. Invalid output SHALL count as a re-evaluation failure. A persisted update or resolved result SHALL, in the same transaction, take source ownership of every triggering inbound record for that suggestion and advance the watermark to the highest triggering message id. A separate result SHALL leave the stored result and home notification unchanged, SHALL advance the watermark to the highest triggering message id, and SHALL NOT take source ownership, so those inbound records become eligible for normal Advice batches. Each watermark SHALL allow at most three re-evaluation attempts with ten minutes between attempts; after exhaustion the suggestion SHALL remain unchanged, the error SHALL be logged, the watermark SHALL advance to the highest triggering message id, and no source ownership SHALL be taken. A later outbound reply SHALL NOT change initial Advice eligibility.

#### Scenario: Operator reply closes the matter

- **GIVEN** suggestion 20 for chat -100 topic 42 was sent with a snapshot whose highest message id is 500
- **WHEN** the operator's outbound message 510 in chat -100 topic 42 is captured and the next tick's analyzer returns resolved
- **THEN** suggestion 20 is marked resolved with a resolution time
- **AND** its watermark becomes 510

#### Scenario: Operator reply leaves the matter open

- **GIVEN** suggestion 20 was sent and the operator's outbound message 510 is captured in the same chat and topic
- **WHEN** the analyzer returns update with a new summary, facts, questions, next step, and reply draft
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

- **WHEN** the operator dismisses suggestion 20 while its re-evaluation is running
- **THEN** the re-evaluation result is discarded and suggestion 20 stays dismissed with its previous content
- **AND** no source ownership is taken for the triggering inbound records

#### Scenario: Follow-up inbound updates the merge target

- **GIVEN** suggestion 20 is the merge target of chat -100 topic 42 with watermark 500
- **WHEN** inbound messages 503 and 505 with text are captured there and the analyzer returns update
- **THEN** suggestion 20's stored result is replaced and its home notification is edited
- **AND** messages 503 and 505 are owned by suggestion 20 and its watermark becomes 505
- **AND** no new Advice batch is created for messages 503 and 505

##### Example: vendor login error follow-up

- **GIVEN** suggestion 63 about a DNG_AGG production login error is the merge target with watermark 16728
- **WHEN** the vendor sends message 16732 adding error code 99 and the analyzer returns update
- **THEN** suggestion 63 shows the error code 99 detail and no suggestion 67 is created

#### Scenario: Unrelated follow-up is released

- **GIVEN** suggestion 20 is the merge target of chat 900 with watermark 700
- **WHEN** inbound message 710 about a different matter is captured and the analyzer returns separate
- **THEN** suggestion 20 keeps its stored result and home notification
- **AND** its watermark becomes 710 and message 710 is not owned by suggestion 20
- **AND** a later tick selects message 710 into a new batch when batch selection limits allow

#### Scenario: Inbound does not trigger a non-target suggestion

- **GIVEN** suggestions 18 and 20 are open in chat 900, and suggestion 20 is the merge target
- **WHEN** only inbound messages arrive in chat 900 after both were sent
- **THEN** suggestion 18 is not re-evaluated

#### Scenario: Re-evaluation failures are bounded

- **WHEN** the analyzer fails three times for the same watermark
- **THEN** suggestion 20 keeps its previous content, the error is logged, no source ownership is taken, and no fourth attempt is made until a newer triggering message is captured
