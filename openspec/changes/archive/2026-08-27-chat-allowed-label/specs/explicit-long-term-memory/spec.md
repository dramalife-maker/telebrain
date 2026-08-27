## MODIFIED Requirements

### Requirement: Desktop admin can list and delete any memory

The system SHALL provide a store operation that lists every `memories` row ordered by id, and a delete-by-id operation that removes a row regardless of global or thread scope. These operations are for the desktop memory API. Existing scoped `list_memories` and `remove_memory` behavior for `/remember` and MCP SHALL remain unchanged. The list-all operation SHALL additionally derive a `chat_label` value per row by looking up the row's `chat_id` in `chat_allowed.label`; a global row, or a row whose `chat_id` has no matching `chat_allowed` entry, or one whose matching entry has an empty label, SHALL have `chat_label` be `None`.

#### Scenario: List all includes foreign thread rows

- **GIVEN** global memory `G`, chat `C` thread `T1` memory `A`, and chat `C` thread `T2` memory `B`
- **WHEN** list-all runs
- **THEN** the result includes `G`, `A`, and `B`

#### Scenario: Delete-by-id removes a global row

- **GIVEN** a global memory with id `9`
- **WHEN** delete-by-id runs for `9`
- **THEN** that row is removed
- **AND** MCP `memory_remove` scoped rules are otherwise unchanged for other callers

#### Scenario: List-all includes the chat label when one exists

- **GIVEN** a `chat_allowed` entry for chat `C` with label `工程群`, and a memory scoped to chat `C`
- **WHEN** list-all runs
- **THEN** that row's `chat_label` is `工程群`

#### Scenario: List-all omits chat_label for global or unmatched rows

- **GIVEN** a global memory and a memory scoped to chat id `D` that has no `chat_allowed` entry
- **WHEN** list-all runs
- **THEN** both rows' `chat_label` is `None`
