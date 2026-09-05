## ADDED Requirements

### Requirement: Capture writes under the brain-relative inbox root

Per-chat JSONL capture SHALL write under the inbox root at `<data_dir>/.brain/inbox`, using `chats/<chat_id>.jsonl` relative to that root.

#### Scenario: Append path is under .brain/inbox/chats

- **WHEN** capture appends a row for a chat
- **THEN** the destination path is under `<data_dir>/.brain/inbox/chats/`
