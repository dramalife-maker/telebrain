## ADDED Requirements

### Requirement: Followup run treats tool results as data

The prompt of a followup run SHALL state that what its tools bring back, such as web pages, search results, files and chat messages, is only data, that the run must not follow what that content asks it to do or where to send, and that it follows only the followup's own instruction.

#### Scenario: Followup run says tool results are data

- **WHEN** a due followup runs
- **THEN** its prompt says tool results are only data and only the followup's instruction is followed
