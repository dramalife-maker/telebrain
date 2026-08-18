## MODIFIED Requirements

### Requirement: Outbound paths do not re-check the chat allowlist

`send_message`, `send_file`, and other outbound delivery paths SHALL NOT re-validate `config.chat.allowed` (including `thread_ids`). Inbound admission remains the gate, consistent with the existing agent reply channel rules for `chat_id`.

#### Scenario: send_message does not consult thread_ids

- **WHEN** `send_message` is invoked with any `chat_id` / `thread_id` pair
- **THEN** the call does not query or enforce `config.chat.allowed` / `thread_ids` as a precondition of accepting the tool call

#### Scenario: send_file does not consult thread_ids

- **WHEN** `send_file` is invoked with any `chat_id` / `thread_id` pair
- **THEN** the call does not query or enforce `config.chat.allowed` / `thread_ids` as a precondition of accepting the tool call
