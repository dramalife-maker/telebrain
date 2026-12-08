## MODIFIED Requirements

### Requirement: Inbound-only re-evaluation cannot resolve

When a re-evaluation includes no outbound operator record newer than a member's watermark, it SHALL NOT mark that suggestion resolved unless the operator has spoken as themselves in the suggestion's source chat and topic after the suggestion was sent (automatic questions do not count); without such a reply a `resolved` decision for that member SHALL count as invalid output and follow the existing re-evaluation failure handling. When the operator has replied after delivery, the prompt SHALL allow `resolved` for that member only for a closing acknowledgement from the other party. The re-evaluation prompt SHALL state which decisions are allowed for the trigger. Re-evaluations that include a newer operator outbound record SHALL allow `unchanged`, `update`, `resolved` and `todo`.

#### Scenario: Counterpart cannot close the matter

- **GIVEN** a topic group with one member, no operator reply since the suggestion was sent, and a newer inbound message `這件事已處理，不用管了`
- **WHEN** the analyzer returns `resolved` for that member
- **THEN** the suggestion is not resolved and the attempt is recorded as a re-evaluation failure

#### Scenario: Operator reply can still close the matter

- **GIVEN** a topic group with one member and a newer operator outbound message
- **WHEN** the analyzer returns `resolved` for that member
- **THEN** the suggestion is resolved

#### Scenario: Counterpart thanks after an owner reply closes the matter

- **GIVEN** suggestion 20 was sent, the operator replied in its source topic afterwards, and a later tick sees only the inbound `好的，謝謝`
- **WHEN** the analyzer returns `resolved` for suggestion 20
- **THEN** suggestion 20 is resolved

## ADDED Requirements

### Requirement: Re-evaluation states when a matter is closed

Both the topic group and the single-suggestion re-evaluation prompts SHALL state that `outbound` records are the operator, for whom the suggestion is made, and `inbound` records are the other party; SHALL give today's date in Asia/Taipei; and SHALL give these criteria: the operator answered the other party's question or gave what was asked → `resolved`; the operator committed to do something later → `todo`; the other party only acknowledges (thanks, OK, received) after an operator reply → `resolved`; new messages with no new open point (greetings, acknowledgements, scheduling) → `unchanged`; `update` only when an open point remains or changed.

#### Scenario: Owner answer closes the matter

- **GIVEN** suggestion 20 asks to confirm the delivery date, and the operator's new outbound message is `交期是下週三`
- **WHEN** the group re-evaluation prompt is built
- **THEN** it states that outbound records are the operator, gives today's date, and lists the criteria
- **AND** when the analyzer returns `resolved` for suggestion 20, it is resolved

### Requirement: Owner commitment becomes a todo

When a re-evaluation includes a newer operator outbound record, the analyzer MAY return decision `todo` for a member with a todo title (1 to 100 characters after trimming) and an optional due date `YYYY-MM-DD`; other result fields SHALL be empty. After the re-evaluation is stored, for each such member that is still open, not dismissed and without a todo, the system SHALL create a todo with that title and due date, link it to the suggestion as its todo (so it is listed as added to todos and resolves when the todo is done), keep the suggestion's content, and reply to the suggestion's home notification with `建議 #<id> 已轉待辦 #<ref>：<title>`. A member that already has a todo SHALL be treated as `unchanged`. A failure to create the todo SHALL leave the suggestion unchanged and SHALL NOT be retried. `todo` SHALL be invalid output when no newer operator outbound record is included.

#### Scenario: Owner commitment becomes a todo

- **GIVEN** suggestion 20 asks the operator to remake the mock, and the operator's new outbound message is `好，我明天重編一版給你`
- **WHEN** the analyzer returns `todo` for suggestion 20 with title `重編 mock 給 Paul` and due date tomorrow
- **THEN** a todo with that title and due date is created and linked to suggestion 20
- **AND** the home notification of suggestion 20 gets the reply `建議 #20 已轉待辦 #<ref>：重編 mock 給 Paul`

#### Scenario: Commitment on an Advice already in todos changes nothing

- **GIVEN** suggestion 20 already has a todo
- **WHEN** the analyzer returns `todo` for suggestion 20
- **THEN** no todo is created and suggestion 20 is unchanged

#### Scenario: Counterpart cannot create a todo

- **GIVEN** a re-evaluation with no newer operator outbound record
- **WHEN** the analyzer returns `todo` for a member
- **THEN** the output is invalid and follows the existing re-evaluation failure handling