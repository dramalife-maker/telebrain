## ADDED Requirements

### Requirement: Ninth scenario batch for proactive advice, advice discussion and todo destination

The suite SHALL include tests that pass against the Rust executable, run twice, for the `inbox-proactive-advice` (except the MTProto topic lookup), `inbox-advice-thread` and `inbox-todo-destination` Requirements listed in the `contract-tests-batch9` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written in `openspec/specs`. Inbox input SHALL be driven through the fake inbox feed. Retries, expiry and re-evaluation SHALL be driven deterministically (scripted agent answers, scripted failures, configured times or manual triggers) rather than by repeated runs; a scenario that cannot be made deterministic within 90 seconds SHALL be omitted and recorded in the README. The first to eighth batches SHALL keep passing against the Rust executable.

#### Scenario: Advice is delivered once to the home

- **GIVEN** proactive advice is enabled and a whitelisted chat receives a request-like message through the fake feed
- **WHEN** the fake agent's analysis returns one suggestion
- **THEN** the fake Bot API receives exactly one advice message to the home with its source label

#### Scenario: Operator reply resolves the advice

- **GIVEN** a sent advice for a source chat
- **WHEN** the operator's outbound reply arrives through the feed and the fake agent's re-evaluation marks it resolved
- **THEN** the advice leaves the inbox listing as resolved

#### Scenario: mcp_agent destination

- **GIVEN** the todo destination is `mcp_agent` pointing to a fake MCP server
- **WHEN** an advice is added to todos
- **THEN** the fake MCP server receives the create call with the record id marker and the advice stores the returned reference

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to ninth batch test passes both times
