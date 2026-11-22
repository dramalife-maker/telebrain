## ADDED Requirements

### Requirement: Eighth scenario batch for inbox capture, digest and API

The suite SHALL include tests that pass against the Rust executable, run twice, for the `inbox-capture`, `inbox-whitelist-labels`, `inbox-digest`, `inbox-http-api` and `forward-fyr-label` Requirements listed in the `contract-tests-batch8` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written in `openspec/specs`. Inbox input SHALL be driven through a fake feed that follows the protocol documented for `TELEBRAIN_INBOX_TEST_FEED_URL`. Timing-dependent behavior SHALL be driven deterministically (manual triggers, scripted feed order, configured times) rather than by repeated runs; a scenario that cannot be made deterministic within 90 seconds SHALL be omitted and recorded in the README. The first to seventh batches SHALL keep passing against the Rust executable.

#### Scenario: Whitelisted group mention is captured

- **GIVEN** the inbox is enabled with group `-100777` whitelisted and the fake feed reports the operator identity
- **WHEN** the feed sends a message in that group that mentions the operator, followed by one that does not
- **THEN** only the mentioning message is appended to that chat's JSONL, with the chat title stored

#### Scenario: Digest asks for confirmation before adding a todo

- **GIVEN** a captured unreplied request and a fake agent whose classifier marks it as a todo candidate
- **WHEN** the digest is triggered through MCP
- **THEN** the fake Bot API receives a confirmation message to the home with confirm buttons, and no todo is created until the confirm callback arrives

#### Scenario: Inbox listing API

- **WHEN** a client calls the inbox listing API after the digest produced a candidate
- **THEN** the candidate is listed with the fields and status defined by `inbox-http-api`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to eighth batch test passes both times
