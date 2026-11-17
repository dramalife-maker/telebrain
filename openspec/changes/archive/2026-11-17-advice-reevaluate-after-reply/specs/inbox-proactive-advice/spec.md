## ADDED Requirements

### Requirement: Re-evaluation of sent Advice after operator replies

Advice SHALL re-evaluate a sent, non-dismissed, non-resolved suggestion when the captured records of its source chat and normalized thread key contain an outbound operator message whose message id is greater than the suggestion's re-evaluation watermark. The watermark SHALL start at the highest source or context message id in the suggestion's stored input snapshot and SHALL be persisted per suggestion. Re-evaluation SHALL run inside the existing ten-minute Advice tick, SHALL NOT add a waiting period after the last inbound, and SHALL process at most three suggestions per tick in addition to the existing new-batch limit. Only outbound records captured within the existing twenty-four-hour selection window and from a chat still in the current whitelist SHALL trigger re-evaluation. The re-evaluation input SHALL contain the stored snapshot, the stored result, and the captured records of the same chat and topic newer than the snapshot, capped at 16000 Unicode characters; it SHALL preserve the original anchor messages and every triggering outbound message and discard the oldest other context first. Re-evaluation SHALL NOT take source ownership of the newer records, so newer inbound records remain eligible for normal Advice batches. Re-evaluation SHALL use the same isolated analysis session constraints as initial analysis. The analyzer SHALL return JSON with decision equal to resolved or update; an update result SHALL satisfy the suggest result content and size constraints. Invalid output SHALL count as a re-evaluation failure. Each watermark SHALL allow at most three re-evaluation attempts with ten minutes between attempts; after exhaustion the suggestion SHALL remain unchanged, the error SHALL be logged, and the watermark SHALL advance to the highest triggering message id. A later outbound reply SHALL NOT change initial Advice eligibility.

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

#### Scenario: No operator reply means no analyzer call

- **WHEN** only inbound messages arrive after suggestion 20 was sent
- **THEN** suggestion 20 is not re-evaluated and the inbound messages remain eligible for normal Advice batches

#### Scenario: Re-evaluation failures are bounded

- **WHEN** the analyzer fails three times for the same watermark
- **THEN** suggestion 20 keeps its previous content, the error is logged, and no fourth attempt is made until a newer outbound message is captured

---
### Requirement: Home notification follows re-evaluated Advice

After a re-evaluation result is persisted, Advice SHALL edit the suggestion's existing home notification identified by its saved home chat, home thread, and sent message id through the ChatAdapter, without sending a new message and without running a model turn. For an update result the edited text SHALL be formatted by the same rules as initial delivery from the new result. For a resolved result the edited text SHALL state that the Advice has ended because the operator handled it in the source chat, SHALL keep the Advice id and source chat and topic identity, and SHALL NOT contain the previous summary, facts, questions, next step, or reply draft. Advice SHALL NOT delete the home notification. An edit failure SHALL be logged, SHALL NOT be retried, and SHALL NOT roll back the persisted result; a platform response that the text is unchanged SHALL count as success.

#### Scenario: Updated notification text

- **WHEN** suggestion 20 is updated by re-evaluation
- **THEN** the home message with its saved sent message id is edited to show the new next step, questions, and draft
- **AND** no additional message is sent to the home chat

#### Scenario: Resolved notification text

- **WHEN** suggestion 20 is resolved by re-evaluation
- **THEN** its home message is edited to a short ended notice carrying Advice id 20 and its source chat and topic
- **AND** the edited message contains none of the previous suggestion text

#### Scenario: Edit failure keeps the stored result

- **WHEN** editing the home message fails because the message no longer exists
- **THEN** the updated or resolved state remains persisted and the failure is logged once

---
### Requirement: Resolved Advice leaves operator surfaces

A resolved suggestion SHALL NOT be listed by the Inbox listing API or the console Inbox, SHALL NOT be counted as pending, SHALL NOT be dismissable or restorable, and SHALL NOT be re-evaluated again. Resolution SHALL NOT be reversible by the operator. A resolved suggestion and its source ownership SHALL follow the existing thirty-day terminal retention.

#### Scenario: Resolved advice disappears from the inbox

- **GIVEN** suggestion 20 is resolved
- **WHEN** the console requests the Inbox list
- **THEN** suggestion 20 is not listed and is not counted as pending

## MODIFIED Requirements

### Requirement: Direct replies restore discussion context

On an ordinary operator message replying to a delivered suggestion, Brain SHALL match the incoming conversation id, normalized thread id, and reply_to_message_id to the persisted Advice delivery. On an exact match with a suggestion that is not resolved, it SHALL add the saved analysis, reflecting any re-evaluation update, and bounded source snapshot as external reference context to that user turn. It SHALL use the existing conversation session for the discussion, including after process restart or session replacement. Without a retained exact match, or when the matched suggestion is resolved, it SHALL use normal message handling and SHALL NOT guess among multiple suggestions. Advice input SHALL NOT itself authorize external writes or replies.

#### Scenario: Direct reply after restart

- **WHEN** the operator replies to a retained suggestion after telebrain restarts or recreates its Brain session
- **THEN** the model receives that suggestion and its saved source context with the new user message

#### Scenario: Reply in another conversation cannot resolve Advice

- **WHEN** reply_to_message_id matches a saved message id but conversation id or topic differs
- **THEN** no Advice source context is attached

#### Scenario: Unrelated or pruned reply uses normal conversation

- **WHEN** a message has no matching retained Advice delivery
- **THEN** normal Brain handling continues without attaching an arbitrary suggestion

#### Scenario: Reply to an updated suggestion uses the new content

- **WHEN** the operator replies to the home message of a suggestion updated by re-evaluation
- **THEN** the attached context contains the updated result, not the previous version

#### Scenario: Reply to a resolved suggestion uses normal conversation

- **WHEN** the operator replies to the home message of a resolved suggestion
- **THEN** no Advice context is attached and normal Brain handling continues