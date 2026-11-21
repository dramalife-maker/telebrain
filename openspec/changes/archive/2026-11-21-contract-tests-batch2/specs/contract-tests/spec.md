## ADDED Requirements

### Requirement: Second scenario batch for commands, memory and session summaries

The suite SHALL include tests that pass against the Rust executable, run twice, for these Requirements: `chat-allowlist` "Only the configured admin can trigger slash commands"; `brain-session-reload` "User can force-reload the brain session via slash command" and "Help lists the reset command"; `explicit-long-term-memory` "User can manage memories via /remember", "Brain can manage memories via MCP tools", "New main-chat sessions receive the memory list after briefing", "Memory writes enforce size limits" and "Memory entries carry a chat/thread scope"; and `session-reset-summary` "Main-chat session is summarized before TTL or reset close", "Summary failures do not block close or clear prior summary" and "Fresh main-chat sessions receive the stored summary after briefing". Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. The fake agent SHALL be extended only as needed to drive and observe these scenarios, such as answering a summary request and recording the briefing, memory list and summary each session receives. The first batch SHALL keep passing against the Rust executable.

#### Scenario: Non-admin slash command is ignored

- **GIVEN** an allowed chat whose configured admin is user 1
- **WHEN** allowed user 2 sends `/reset` through the fake Bot API
- **THEN** the agent session is not reloaded and the command is not handled as a command

#### Scenario: Reset reloads with summary and memories

- **GIVEN** a main-chat session that has exchanged one message and one stored memory
- **WHEN** the admin sends `/reset` and the fake agent answers the summary request with `上次在談報價`
- **THEN** the next message opens a new agent session whose received context contains the briefing, the memory list and `上次在談報價`

#### Scenario: Memory size limit

- **WHEN** the brain calls `memory_add` with content longer than the configured limit
- **THEN** the tool returns the size-limit error and no memory is stored

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first and second batch test passes both times

