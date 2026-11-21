## ADDED Requirements

### Requirement: Seventh scenario batch for attachments and todo sync

The suite SHALL include tests that pass against the Rust executable, run twice, for the `telegram-document-upload`, `doc-download-cleanup`, `todo-sync-connectors`, `todo-connector-params` and `todo-sync` Requirements listed in the `contract-tests-batch7` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written in `openspec/specs`. The fake Bot API SHALL serve `getFile` and file downloads, and a fake external MCP server SHALL record tool calls and their arguments and return scripted results. Time-driven behavior SHALL be triggered through manual APIs or shortened intervals; a test that cannot complete within 90 seconds SHALL be omitted and recorded in the README. The first to sixth batches SHALL keep passing against the Rust executable.

#### Scenario: Document is stored and announced to the agent

- **GIVEN** the fake Bot API serves a document `report.pdf`
- **WHEN** an allowed user sends that document with caption `幫我看`
- **THEN** the file is stored under the Rust naming rule and the agent prompt contains the attachment notice and `幫我看`

#### Scenario: Sync pushes a todo through the connector

- **GIVEN** an enabled connector pointing to the fake MCP server whose `create_tool` returns an external id `EXT-1`
- **WHEN** a todo routed to that connector is created and a sync run is triggered
- **THEN** the fake MCP server receives the `create_tool` call with the rendered arguments and the todo's sync link stores `EXT-1`

#### Scenario: Missing required parameter holds the push

- **GIVEN** a connector with a required parameter that the todo does not provide
- **WHEN** a sync run is triggered
- **THEN** the fake MCP server receives no call for that todo and its sync status reports the missing parameter

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to seventh batch test passes both times
