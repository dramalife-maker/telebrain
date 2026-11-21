# go-commands-memory Specification

## Purpose

Requires the Go reimplementation's slash commands, long-term memory, session context injection and reset summaries to behave like the Rust implementation, as verified by the second contract test batch.

## Requirements

### Requirement: Slash command parity

The Go implementation SHALL handle `/help`, `/reset` and `/remember` only for the configured admin, with the same parsing, usage texts and replies as the Rust implementation, and SHALL treat a slash command from a non-admin allowed user as the Rust implementation does.

#### Scenario: Command contract tests

- **WHEN** `Test_SlashCommands_AdminOnly_IgnoreNonAdmin`, `Test_SlashCommands_AdminCanUse`, `Test_Help_ListsResetAndRemember` and the `Test_Remember_Commands_*` tests run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-commands-memory
updated: 2026-11-21
code:
  - application/memory
  - application/session
  - controllers/memory
  - controllers/session
  - database/repository/memory.go
  - domain/command
  - domain/memory
  - domain/session
  - services/brain
  - services/conversation/commands.go
  - services/conversation/service.go
  - services/mcp/memory_tools.go
-->

---
### Requirement: Long-term memory parity

The Go implementation SHALL store memories with the same chat and thread scope, content length limit and per-scope count limit as the Rust implementation, SHALL serve `/api/memories` with the same shape, and SHALL provide MCP `memory_add`, `memory_list`, `memory_update` and `memory_remove` with the same arguments, scope rules and error texts. Writes SHALL go through application commands and SHALL publish the `memory` event topic after commit.

#### Scenario: Memory contract tests

- **WHEN** `Test_MemoryTools_ManageOwnScopeOnly`, `Test_MemoryWrites_RejectEmptyAndOversizedContent` and `Test_MemoryWrites_CountLimitAppliesPerScope` run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-commands-memory
updated: 2026-11-21
code:
  - application/memory
  - application/session
  - controllers/memory
  - controllers/session
  - database/repository/memory.go
  - domain/command
  - domain/memory
  - domain/session
  - services/brain
  - services/conversation/commands.go
  - services/conversation/service.go
  - services/mcp/memory_tools.go
-->

---
### Requirement: Session context injection parity

A new main-chat agent session in the Go implementation SHALL receive, in order, the briefing, the visible memory list when non-empty, and the stored summary when present, with the same texts as the Rust implementation; the memory list SHALL go only to the configured home and SHALL be skipped for non-main-chat sessions. `/api/sessions` SHALL match the Rust implementation.

#### Scenario: Injection contract tests

- **WHEN** `Test_NewMainChatSession_ReceivesVisibleMemoriesAfterBriefing`, `Test_NewSession_SkipsMemoryList_WhenNoneVisibleOrNotMainChat` and `Test_NewSession_MemoryList_GoesToConfiguredHomeOnly` run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-commands-memory
updated: 2026-11-21
code:
  - application/memory
  - application/session
  - controllers/memory
  - controllers/session
  - database/repository/memory.go
  - domain/command
  - domain/memory
  - domain/session
  - services/brain
  - services/conversation/commands.go
  - services/conversation/service.go
  - services/mcp/memory_tools.go
-->

---
### Requirement: Reset summary parity

On `/reset` the Go implementation SHALL ask the agent for a summary of the main-chat session, SHALL NOT deliver `send_message` calls made during that summary turn, SHALL store the summary, and SHALL immediately open a new session that receives the briefing, memory list and summary, as the Rust implementation does. A failed summary SHALL NOT block the reset and SHALL NOT clear the previously stored summary. A non-main-chat session key SHALL skip the summary, and with a home thread configured only the home SHALL be summarized.

#### Scenario: Reset contract tests

- **WHEN** `Test_Reset_ReloadsSession_WithFreshBriefing`, `Test_Reset_SummarizesMainChat_AndInjectsIntoNewSession`, `Test_Reset_SummaryFailure_KeepsPreviousSummary_Table`, `Test_Reset_DropsSendMessageFromSummaryTurn`, `Test_Reset_NonMainChatKey_SkipsSummary` and `Test_Reset_HomeThread_SummarizesOnlyHome` run against the Go executable
- **THEN** they pass

<!-- @trace
source: go-commands-memory
updated: 2026-11-21
code:
  - application/memory
  - application/session
  - controllers/memory
  - controllers/session
  - database/repository/memory.go
  - domain/command
  - domain/memory
  - domain/session
  - services/brain
  - services/conversation/commands.go
  - services/conversation/service.go
  - services/mcp/memory_tools.go
-->