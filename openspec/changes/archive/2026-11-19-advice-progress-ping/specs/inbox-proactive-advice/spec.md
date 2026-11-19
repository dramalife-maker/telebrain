## ADDED Requirements

### Requirement: Counterpart follow-up update notifies the operator

After a re-evaluation update result is persisted and the suggestion's home notification is edited, Advice SHALL send one new plain message through the ChatAdapter to the suggestion's saved home chat and home thread, as a reply to the saved sent message id, when at least one triggering record of that re-evaluation is an inbound record. The message text SHALL be `建議 #<id> 有新進展：<summary>` where `<summary>` is the updated summary truncated to 200 Unicode characters. Advice SHALL NOT send this message for an update triggered only by outbound operator records, for a resolved or separate result, or for a failed re-evaluation. A sent message SHALL be recorded as a brain discussion message of that suggestion with via `telegram`, the home chat id and thread id, and its platform message id, so that a direct reply to it resolves to the same suggestion. A send failure SHALL be logged once, SHALL NOT be retried, and SHALL NOT roll back the persisted update.

#### Scenario: Counterpart follow-up sends a progress message

- **GIVEN** suggestion 63 was delivered as home message 900 and is the merge target of its topic
- **WHEN** a counterpart inbound message triggers re-evaluation and the analyzer returns update with summary `廠商補充 ErrorCode 99`
- **THEN** home message 900 is edited and one new message `建議 #63 有新進展：廠商補充 ErrorCode 99` is sent as a reply to message 900
- **AND** that new message is recorded as a brain discussion message of suggestion 63

#### Scenario: Operator-only update stays silent

- **WHEN** only an outbound operator message triggers re-evaluation of suggestion 63 and the analyzer returns update
- **THEN** home message 900 is edited and no new message is sent

#### Scenario: Reply to the progress message continues the discussion

- **GIVEN** the progress message for suggestion 63 was recorded with platform message id 905
- **WHEN** the operator replies to message 905 in the home chat
- **THEN** the reply resolves to suggestion 63

#### Scenario: Progress message failure keeps the update

- **WHEN** sending the progress message fails
- **THEN** suggestion 63 keeps the updated result, the failure is logged once, and no retry is made
