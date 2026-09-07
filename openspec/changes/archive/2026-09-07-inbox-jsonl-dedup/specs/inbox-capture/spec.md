## ADDED Requirements

### Requirement: Per-chat JSONL append is idempotent on message identity

When appending an inbox record to a chat JSONL file, the system SHALL treat `(thread_id, message_id)` as the identity key within that chat file. If a line with the same identity already exists in the file (including identities discovered via an in-memory index rebuilt from the file), the system SHALL NOT append another line for that identity. A distinct `message_id`, or the same `message_id` with a different `thread_id`, SHALL still be appended. Hot-path duplicate checks SHALL NOT require a full-file scan on every append after the chat index has been loaded for the current process.

#### Scenario: Retransmitted message is not written twice

- **WHEN** an inbound record with `message_id` `100` and `thread_id` `null` is appended successfully
- **AND** the same identity is presented to append again
- **THEN** the chat JSONL still contains exactly one line for that identity

#### Scenario: Different message ids still append

- **WHEN** records with `message_id` `100` and `message_id` `101` in the same chat and same `thread_id` are appended
- **THEN** the chat JSONL contains two lines

#### Scenario: Same message id in different threads appends separately

- **WHEN** two records share `message_id` `50` but use `thread_id` `"2"` and `thread_id` `"99"`
- **THEN** both lines are present in the chat JSONL

#### Scenario: Restart still respects identities already on disk

- **WHEN** a chat JSONL already contains identity `(null, 100)`
- **AND** the process has no warm in-memory index for that chat
- **AND** append is attempted again for `(null, 100)`
- **THEN** no additional line is written for that identity

##### Example: gap redelivery of one DM

- **GIVEN** chat `998298415` JSONL already has one line for `message_id` `1254314` with `thread_id` null
- **WHEN** catch-up or gap recovery presents the same message again
- **THEN** the file line count for that identity remains 1
