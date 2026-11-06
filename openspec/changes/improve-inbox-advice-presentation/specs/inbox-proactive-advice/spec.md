## ADDED Requirements

### Requirement: Readable and durable Advice source labels

Advice SHALL use captured or resolved chat and topic titles for display and SHALL retain source ids for internal identity. Source titles SHALL survive database reloads; existing databases SHALL gain nullable title columns idempotently. Notification sources SHALL use chat title followed by topic title when a topic exists, and chat title alone otherwise. Each unavailable title SHALL fall back to its corresponding id with an explicit temporary-unavailability label. Display titles SHALL be bounded and normalized to one line, and the entire notification SHALL remain within the adapter length limit.

#### Scenario: Captured titles survive a restart

- **WHEN** a source has chat title 營運討論群 and topic title 活動名單 and its Advice batch is saved and loaded again
- **THEN** notification source is 營運討論群 › 活動名單
- **AND** normal display does not require the operator to recognize numeric ids

#### Scenario: Missing titles and private chats

- **WHEN** a retained batch has no titles
- **THEN** its source uses ids with a temporary-unavailability label
- **AND** a batch with no topic omits the topic component

#### Scenario: Long titles fit the notification limit

- **WHEN** source names contain line breaks or long Unicode text and the suggestion is near the output limit
- **THEN** the source remains one line and the entire message respects the adapter length limit
- **AND** the full saved analysis remains intact

### Requirement: Bounded topic lookup through the existing user connection

Missing topic titles SHALL be queried through the existing ReceiveHub live client and session using messages.GetForumTopicsById for the exact source peer and topic. Lookup SHALL time out within five seconds and SHALL NOT open another user-client session. Only a matching, available, non-empty topic title SHALL be accepted and cached. Existing synchronous title resolution SHALL read the shared cache without blocking on network I/O. Failed lookup SHALL NOT fail Advice analysis or delivery.

#### Scenario: Cached topic requires no connection

- **WHEN** the exact chat/topic title is cached and no live client exists
- **THEN** the cached title is used without a network lookup

#### Scenario: Offline or missing topic falls back

- **WHEN** no live client exists or Telegram does not return a usable title for the requested topic id
- **THEN** Advice remains deliverable with explicit id fallback
- **AND** another topic's title is not substituted

### Requirement: Explicit Advice language and evidence boundaries

The Advice prompt SHALL explicitly request Traditional Chinese for summary, facts, questions, and next_step. It SHALL request reply_draft in the original conversation language, preserve proper nouns, and retain the existing JSON schema and tool restrictions. It SHALL distinguish captured message text from unfetched linked documents and SHALL NOT claim to have read linked content absent from the input.

#### Scenario: English conversation with a link

- **WHEN** captured English messages contain a spreadsheet URL but no spreadsheet contents
- **THEN** the prompt requires Traditional Chinese analysis and an English draft when drafting is useful
- **AND** it forbids treating the spreadsheet contents as known facts
