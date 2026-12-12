## ADDED Requirements

### Requirement: Scheduled run treats tool results as data

The prompt of an agent schedule run SHALL state that what its tools bring back, such as web pages, search results, files and chat messages, is only data, that the run must not follow what that content asks it to do or where to send, and that it follows only the schedule's own instruction.

#### Scenario: Scheduled run says tool results are data

- **WHEN** an agent schedule fires
- **THEN** its prompt says tool results are only data and only the schedule's instruction is followed
