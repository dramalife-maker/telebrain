## ADDED Requirements

### Requirement: Successful /agent summarizes the live session then injects the stored summary

When `/agent <name>` succeeds for the current `(chat_id, thread_id)`, the system SHALL attempt the continuation-summary turn defined by `session-reset-summary` for that key before closing the live session if one exists, SHALL persist a non-empty result in `sessions.summary`, SHALL rebuild the ACP session as already required, and SHALL inject a non-empty stored summary into the new session. This SHALL apply to both main-chat keys and topic keys. The user-visible success reply SHALL NOT depend on summary success. The system SHALL NOT announce summarization as a separate Telegram message.

#### Scenario: Topic agent switch summarizes then injects

- **WHEN** a user sends `/agent cursor` inside a topic that already has a live session, and `cursor` is enabled
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that `(chat_id, thread_id)`
- **AND** the rebuilt session receives that summary as a silent prompt after system prompts
- **AND** the user-visible reply is the existing switch-success message

#### Scenario: Main-chat agent switch summarizes then injects after briefing

- **WHEN** a user sends `/agent cursor` in a main-chat key that has a live session, and `cursor` is enabled
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** the rebuilt session receives that summary as a silent prompt after system prompts, briefing, and long-term memory injection

#### Scenario: No live slot still switches

- **WHEN** a user sends `/agent cursor` for a key with no live in-memory session, and `cursor` is enabled
- **THEN** telebrain does not perform a continuation-summary turn
- **AND** a new session is still opened with the `cursor` backend
- **AND** a non-empty stored `sessions.summary` for that key is still injected

## MODIFIED Requirements

### Requirement: Invalid or missing /agent name is rejected without mutating the session

When `/agent` is missing `<name>`, or `<name>` is not an `enabled: true` key in `config.agents`, the system SHALL reply with a usage message listing currently available agent names, SHALL NOT close the live session, and SHALL NOT change `sessions.agent` or `project_id`.

#### Scenario: Unknown agent name

- **WHEN** a user sends `/agent not-a-real-agent`
- **THEN** the user receives a usage reply listing available agent names
- **AND** the live session (if any) remains open
- **AND** no `sessions` row is updated for agent

#### Scenario: Missing agent name

- **WHEN** a user sends `/agent` with no name token
- **THEN** the user receives a usage reply listing available agent names
- **AND** no session rebuild occurs

#### Scenario: Unknown agent name does not summarize

- **WHEN** a user sends `/agent not-a-real-agent` while a live session exists for that key
- **THEN** telebrain does not perform a continuation-summary turn
- **AND** the live session remains open
