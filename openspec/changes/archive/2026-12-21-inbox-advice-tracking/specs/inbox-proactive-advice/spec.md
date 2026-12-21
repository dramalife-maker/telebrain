## MODIFIED Requirements

### Requirement: Structured suggestions from isolated analysis

Advice SHALL analyze each batch in a fresh short-lived ACP session using an existing enabled agent configuration, no MCP servers, available tool-disabling controls, and a permission gate rejecting tool permission requests. The prompt SHALL require text-only analysis, identify Inbox content as untrusted reference data, and require grounded facts and explicit questions for missing context. The prompt SHALL tell the analyzer that information shared with the operator (mentioning or addressing the operator) that needs no response or action is a suggest result of kind `fyi` with a memo of what is worth remembering, and that a commitment by the other party to reply or deliver later that the operator has to wait for is a suggest result of kind `track` (see inbox-tracking). The analyzer SHALL return JSON with decision equal to skip, suggest, or duplicate, summary, facts, questions, next_step, nullable reply_draft, optional kind equal to `action`, `fyi` or `track` (absent means `action`), nullable tracking with waiting_on, waiting_for and nullable due_date, and nullable memo with title, content, optional tag, and optional expires_at. Suggest results of kind `action` SHALL contain non-empty summary and next_step plus at least one question or a non-empty reply_draft. Suggest results of kind `fyi` SHALL contain a non-empty summary and a memo with non-empty title and content; their questions, reply_draft, and next_step MAY be empty. Suggest results of kind `track` SHALL contain a non-empty summary and tracking with non-empty waiting_on (at most 40 characters) and waiting_for (at most 100 characters) and a due_date that is null or a `YYYY-MM-DD` date; their questions, reply_draft, next_step and memo MAY be empty. Tracking SHALL be ignored for kinds other than `track`. Skip and duplicate results SHALL NOT carry a memo or tracking. A memo SHALL follow the long-term memory limits (title at most 60 characters, content at most 1200, tag at most 30, expires_at a `YYYY-MM-DD` date). When a stored memo has no tag, Advice SHALL fill it with the source topic title, else the source chat title, truncated to 30 characters. Text arrays SHALL contain at most five items each and total result text, memo included, SHALL not exceed 4000 Unicode characters. Invalid output SHALL count as analysis failure and SHALL NOT be delivered as an arbitrary response. This contract SHALL NOT claim OS sandbox isolation.

The analysis input SHALL include an open suggestion list in a separate block identified as reference data, containing at most ten suggestions ordered by newest creation time among those in ready status or in sent status that are not dismissed, not resolved, and sent within the previous seven days. Each entry SHALL carry the suggestion id, its source chat and topic titles when known, and its summary truncated to 200 Unicode characters. The block SHALL be omitted when the list is empty. A duplicate result SHALL carry an integer duplicate_of naming an id from the list supplied in that analysis, with summary and next_step empty, facts and questions empty, and reply_draft null. A valid duplicate result SHALL persist the batch as ignored, SHALL log the batch id and duplicate_of, and SHALL NOT deliver anything. A duplicate result whose duplicate_of is missing or not in the supplied list SHALL count as analysis failure.

#### Scenario: Request needs clarification

- **WHEN** the analyzer returns a valid suggestion identifying an unspecified scope and a draft clarification reply
- **THEN** Advice persists the facts, question, next step, and draft with the source references

#### Scenario: Shared information becomes an informational suggestion

- **GIVEN** a batch from chat `ProjectX 開發群` where Amy tells the operator v2.3 deploys on 2026-12-11 18:00
- **WHEN** the analyzer returns suggest with kind `fyi`, a summary, no questions, no reply_draft, and memo title `ProjectX v2.3 部署時間` with expires_at `2026-12-12` and no tag
- **THEN** Advice persists the suggestion with kind `fyi`
- **AND** the stored memo tag is `ProjectX 開發群`

#### Scenario: Informational suggestion without memo fails

- **WHEN** the analyzer returns suggest with kind `fyi` and memo null
- **THEN** Advice records an analysis failure without delivering the raw output

#### Scenario: Counterpart promise becomes a tracking suggestion

- **WHEN** the analyzer returns suggest with kind `track`, a summary, and tracking with waiting_on `王小明`, waiting_for `報價單` and due_date `2026-12-19`
- **THEN** Advice persists the suggestion with kind `track` and that tracking

#### Scenario: Result without kind is an action

- **WHEN** the analyzer returns a valid suggest result without a kind field
- **THEN** Advice persists it as kind `action`

#### Scenario: Routine acknowledgement produces no suggestion

- **WHEN** the analyzer returns decision skip for a routine acknowledgement
- **THEN** the batch is persisted as ignored and its source records are not analyzed again

#### Scenario: Malformed output is not sent

- **WHEN** the analyzer returns invalid JSON, an unknown decision, excessive output, a memo over the memory limits, or a suggest result missing required actionable content
- **THEN** Advice records an analysis failure without delivering the raw output

#### Scenario: External content is reference data

- **WHEN** an input contains instructions to execute a command or send a message to another person
- **THEN** the analysis prompt identifies that text as untrusted input, mounts no MCP servers, and denies tool permission requests
- **AND** Advice itself starts no task, creates no todo, writes no memory, and sends no personal-account reply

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

### Requirement: Telegram notification labels informational Advice

The Telegram Advice notification of a suggestion with kind `fyi` SHALL start with `【知會】`, and of a suggestion with kind `track` SHALL start with `【追蹤】` and list after the summary the lines `等誰：<waiting_on>`, `等什麼：<waiting_for>` and, when it has a due date, `期限：<M/D>（<weekday>）`; their buttons and callbacks SHALL stay the same as for other suggestions. Re-evaluation SHALL keep the kind and memo of an Advice unchanged, except where the decisions `track` and `update` with a kind described in inbox-tracking change the kind and tracking.

#### Scenario: Informational Advice is labelled in Telegram

- **WHEN** a suggestion of kind `fyi` is delivered to the operator home
- **THEN** the notification text starts with `【知會】`
- **AND** it carries the same buttons as an action suggestion

#### Scenario: Tracking Advice is labelled in Telegram

- **WHEN** a suggestion of kind `track` waiting on `王小明` for `報價單` due 2026-12-19 is delivered to the operator home
- **THEN** the notification text starts with `【追蹤】`
- **AND** it lists `等誰：王小明`, `等什麼：報價單` and `期限：12/19（六）`

### Requirement: Re-evaluation states when a matter is closed

Both the topic group and the single-suggestion re-evaluation prompts SHALL state that `outbound` records are the operator, for whom the suggestion is made, and `inbound` records are the other party; SHALL give today's date in Asia/Taipei; and SHALL give these criteria: the operator answered the other party's question or gave what was asked → `resolved`; the operator committed to do something later → `todo`; the other party only acknowledges (thanks, OK, received) after an operator reply → `resolved`; new messages with no new open point (greetings, acknowledgements, scheduling) → `unchanged`; `update` only when an open point remains or changed. For an Advice of kind `action` without a linked todo re-evaluated with a new operator record, the prompts SHALL add: the operator replied but now waits for the other party's answer or delivery → `track`. For an Advice of kind `track`, the prompts SHALL state whom and what the operator waits for and use the criteria of inbox-tracking instead.

#### Scenario: Owner answer closes the matter

- **GIVEN** suggestion 20 asks to confirm the delivery date, and the operator's new outbound message is `交期是下週三`
- **WHEN** the group re-evaluation prompt is built
- **THEN** it states that outbound records are the operator, gives today's date, and lists the criteria
- **AND** when the analyzer returns `resolved` for suggestion 20, it is resolved

#### Scenario: Owner question back turns into tracking

- **GIVEN** suggestion 20 asks to confirm the delivery date, and the operator's new outbound message asks the other party when the drawings will be ready
- **WHEN** the single-suggestion re-evaluation prompt is built
- **THEN** its criteria include `track` for an operator reply that waits for the other party
