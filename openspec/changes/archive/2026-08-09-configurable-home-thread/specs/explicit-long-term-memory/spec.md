## MODIFIED Requirements

### Requirement: New main-chat sessions receive the memory list after briefing

When telebrain opens a **new** underlying ACP session for a main-chat key (as defined by the operator home classification: with `home_thread_id` unset, `thread_id` absent / NULL; with `home_thread_id` set, the `(group_id, home)` key only) and at least one memory row exists, the system SHALL send one silent prompt turn containing the current memory list after the main-chat briefing (and after project/thread system prompts when those apply). When the memory list is empty, the system SHALL NOT send that extra turn. Non-main-chat keys (including task topics and, when home is set, `(group_id, None)`) SHALL NOT receive this memory injection. Successful resume (`is_new` false) SHALL NOT reinject the memory list solely because memories exist.

#### Scenario: New main-chat session is injected with memories

- **WHEN** a new underlying ACP session is opened for a main-chat key
- **AND** at least one memory row exists
- **THEN** after system prompts and briefing, telebrain prompts the new session with the current memory list
- **AND** that injection turn is not relayed to the user as a chat message

#### Scenario: Task topics skip memory injection

- **WHEN** a new underlying ACP session is opened for a non-main-chat key
- **THEN** telebrain does not send a memory-list injection turn for that session

#### Scenario: Configured home receives injection; General on group_id does not

- **GIVEN** `group_id = G`, `home_thread_id = 42`, and at least one memory row
- **WHEN** a new session opens for `(G, "42")`
- **THEN** that session receives the memory-list injection
- **WHEN** a new session opens for `(G, None)`
- **THEN** that session does not receive the memory-list injection

### Requirement: Successful add notifies a live main-chat session when present

When a memory entry is successfully created, the system SHALL silently prompt every currently live main-chat session (per the operator home classification) with a short notice that includes the new memory content. The system SHALL NOT notify non-main-chat sessions as part of this path.

#### Scenario: Live main chat is notified

- **WHEN** a memory is added while a main-chat session is live in the registry
- **THEN** that session receives a silent prompt naming the new memory content

#### Scenario: Live topic is not notified

- **WHEN** a memory is added while only a non-main-chat session is live
- **THEN** that session does not receive the memory-added notify prompt

#### Scenario: Notify targets configured home, not General, when home is set

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **AND** live sessions exist for both `(G, "42")` and `(G, None)`
- **WHEN** a memory is added
- **THEN** only `(G, "42")` receives the memory-added notify prompt
