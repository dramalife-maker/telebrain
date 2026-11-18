## MODIFIED Requirements

### Requirement: Digest selects unreplied request-like candidates

For each whitelisted chat with new JSONL activity in the digest window, the system SHALL treat an inbound message as a candidate only when both are true: (1) no later outbound message from the logged-in user exists in the captured log with the same `chat_id` and `thread_id` after that inbound message, and (2) a model judgment classifies the inbound content as a request or task assignment. Messages already marked `captured` or `dismissed` under key `(chat_id, thread_id, message_id)` SHALL NOT become candidates again. An outbound in a different topic of the same group SHALL NOT suppress candidacy for the inbound topic.

An inbound message whose `(chat_id, thread_key, message_id)` is owned by an Advice batch in `ready` or `sent` status, regardless of that batch's dismissal or resolution time, SHALL NOT become a candidate, and the system SHALL NOT invoke the request classifier for it. An inbound message owned only by Advice batches in `pending_analysis`, `ignored`, `failed`, or `expired` status SHALL remain eligible.

#### Scenario: Unreplied task becomes a candidate

- **WHEN** an inbound text asks the operator to do something
- **AND** no later outbound from the operator exists after that message in the same `chat_id` and `thread_id`
- **AND** the model classifies it as a task or request
- **THEN** the digest includes it as a candidate

#### Scenario: Operator reply suppresses candidacy

- **WHEN** an inbound request is followed later by an outbound message from the operator in the same chat and same `thread_id`
- **THEN** that inbound message is not included as a digest candidate

#### Scenario: Reply in another topic does not suppress

- **WHEN** an inbound request is in topic `"42"`
- **AND** the operator later sends outbound only in topic `"99"` of the same group
- **THEN** the inbound in topic `"42"` remains eligible for candidacy subject to model judgment

#### Scenario: Previously dismissed item is not proposed again

- **WHEN** a `(chat_id, thread_id, message_id)` triple is marked `dismissed`
- **THEN** a later digest does not include that triple as a candidate

#### Scenario: Message already surfaced by Advice is skipped

- **GIVEN** inbound message 1787 in chat -1002769941535 is owned by Advice batch 69 in `sent` status
- **WHEN** the digest runs over a window containing message 1787
- **THEN** message 1787 is not a candidate and the classifier is not invoked for it

#### Scenario: Message Advice judged as needing no reply stays eligible

- **GIVEN** inbound message 1800 is owned only by an Advice batch in `ignored` status
- **WHEN** the digest runs and the classifier judges message 1800 a task
- **THEN** message 1800 is a candidate
