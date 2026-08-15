## ADDED Requirements

### Requirement: Memory content can be updated in place

The system SHALL provide a store operation that updates only the `content` of an existing `memories` row identified by id. The update SHALL apply the same trimmed-empty and maximum-character checks as add. The update SHALL NOT change `chat_id` or `message_thread_id`. Updating a missing id SHALL fail without inserting a row.

#### Scenario: Successful content update

- **GIVEN** memory id `3` exists with content `短回覆` and a non-null chat scope
- **WHEN** content is updated to `回覆要更短`
- **THEN** id `3` has content `回覆要更短`
- **AND** its scope columns are unchanged

#### Scenario: Empty update rejected

- **GIVEN** memory id `3` exists
- **WHEN** content is updated to whitespace only
- **THEN** the operation fails
- **AND** the stored content is unchanged

##### Example: guardrails

| input | result |
| ----- | ------ |
| non-empty content within max chars | accepted |
| empty / whitespace-only | rejected |
| longer than max chars | rejected |
| unknown id | rejected |

### Requirement: Desktop admin can list and delete any memory

The system SHALL provide a store operation that lists every `memories` row ordered by id, and a delete-by-id operation that removes a row regardless of global or thread scope. These operations are for the desktop memory API. Existing scoped `list_memories` and `remove_memory` behavior for `/remember` and MCP SHALL remain unchanged.

#### Scenario: List all includes foreign thread rows

- **GIVEN** global memory `G`, chat `C` thread `T1` memory `A`, and chat `C` thread `T2` memory `B`
- **WHEN** list-all runs
- **THEN** the result includes `G`, `A`, and `B`

#### Scenario: Delete-by-id removes a global row

- **GIVEN** a global memory with id `9`
- **WHEN** delete-by-id runs for `9`
- **THEN** that row is removed
- **AND** MCP `memory_remove` scoped rules are otherwise unchanged for other callers

