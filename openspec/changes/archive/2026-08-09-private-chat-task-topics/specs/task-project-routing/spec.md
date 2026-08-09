## MODIFIED Requirements

### Requirement: /task auto-executes the original description in the newly opened session

After the new topic's session is opened (with or without a matched project, and using whichever agent was selected via `--agent` or the brain's default), the system SHALL send the full, unmodified `description` — the text following `/task`, with any leading `--agent <name>` flag already removed — as the first prompt to that session, following the same placeholder-message, streamed-reply-collection, timeout, and error-handling flow used for ordinary conversation turns. The reply the issuing chat receives from the `/task` command itself SHALL only confirm that a new topic was opened (including the new thread id and selected agent) and SHALL NOT claim the chat must be a group; it SHALL NOT wait for the task execution to complete. The execution result SHALL appear as an edited reply inside the new topic.

#### Scenario: Issuer receives a short confirmation while work continues in the topic

- **WHEN** `/task` opens a topic and starts executing the description
- **THEN** the issuing chat receives a short confirmation that the topic was opened
- **AND** the confirmation does not wait for the topic execution to finish

#### Scenario: Confirmation works for private chat /task

- **WHEN** `/task` successfully opens a topic in a private chat
- **THEN** the user receives a confirmation naming the new thread id
- **AND** the confirmation does not say the topic was opened only in a group
