## ADDED Requirements

### Requirement: Followups created in an advice discussion report back to that discussion

A followup created by a turn of an inbox advice discussion SHALL record that advice. When such a followup completes and the advice still exists, its final result SHALL be given as a silent turn to that advice's discussion session instead of the main conversation, and SHALL be recorded in that advice's discussion thread; the followup SHALL be deleted only after that delivery succeeds. When the advice no longer exists, or the followup was not created in an advice discussion, the result SHALL go to the main conversation as before.

#### Scenario: Result returns to the advice discussion

- **WHEN** a followup created while discussing advice A-17 completes with a result
- **THEN** the discussion session of A-17 receives one silent turn with the result
- **AND** the discussion thread of A-17 shows the followup result
- **AND** the main conversation receives no prompt for it

#### Scenario: Advice deleted before completion

- **WHEN** a followup created while discussing an advice completes after that advice was deleted
- **THEN** the main conversation receives the result

#### Scenario: Main conversation followup unchanged

- **WHEN** a followup created in the main conversation completes
- **THEN** the main conversation receives the result

### Requirement: Followup output is formatted as rich messages

The briefing of a followup's short-lived agent SHALL tell it to send progress with `format=richMessage` and to write `result_summary` in paragraphs and lists. When telebrain itself sends a followup's result summary to the chat, it SHALL use the rich message format and resend as plain text when the platform refuses it. Notices that a followup was abandoned, timed out or failed SHALL stay plain text.

#### Scenario: Result summary sent as rich message

- **WHEN** a followup completes with no queued reply and its result summary is sent to the chat
- **THEN** it is sent with the rich message format

#### Scenario: Refused rich message falls back

- **WHEN** the platform refuses the rich message of a result summary
- **THEN** the summary is resent as plain text