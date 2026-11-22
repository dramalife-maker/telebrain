# go-inbox-capture Specification

## Purpose

Requires the Go reimplementation's inbox capture, inbox test feed and per-chat JSONL storage to behave like the Rust implementation, as verified by the eighth contract test batch, with the JSONL safety rules from `docs/design/go-inbox-db.md`.

## Requirements

### Requirement: Inbox test feed parity

The Go implementation SHALL support `TELEBRAIN_INBOX_TEST_FEED_URL` with the protocol documented in `contract-tests/README.md` and the same behavior as the Rust implementation: when set, inbox receive SHALL long-poll the feed instead of using MTProto, the inbox SHALL be treated as active without a session file or API credentials provided the user-client configured flag is true, features that need a live user client SHALL report it unavailable, invalid values SHALL fail startup naming the variable, one warning with the host SHALL be logged, and the value SHALL NOT be exposed or stored.

#### Scenario: Feed drives capture

- **WHEN** the batch-eight capture contract tests run against the Go executable with a fake feed
- **THEN** they pass


<!-- @trace
source: go-inbox-capture
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakefeed.go
  - contract-tests/harness/inbox.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_thread_test.go
  - contract-tests/inbox_todo_destination_test.go
-->

---
### Requirement: Inbox capture parity

The Go implementation SHALL map observed messages to inbox records as the Rust implementation does, SHALL apply separate DM and group whitelists with optional display labels, SHALL require a mention of or reply to the operator for group messages, SHALL append inbound and operator outbound messages to one JSONL file per chat under the brain-relative inbox root with chat and topic names and media metadata, SHALL append each message identity only once, and SHALL prefix forwarded text messages to the bot with the FYR source label.

#### Scenario: Capture contract tests

- **WHEN** the batch-eight `inbox-capture`, `inbox-whitelist-labels` and `forward-fyr-label` contract tests run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-inbox-capture
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakefeed.go
  - contract-tests/harness/inbox.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_thread_test.go
  - contract-tests/inbox_todo_destination_test.go
-->

---
### Requirement: JSONL writes do not lose records

The Go implementation SHALL NOT store processing status in the JSONL files. Retention pruning SHALL rewrite a file through a temporary file that is synced and renamed, while holding the same per-file lock as appends; appends SHALL close the file after each write. Before appending, a file that does not end with a newline SHALL receive one, and readers SHALL skip malformed lines.

#### Scenario: Append during prune

- **GIVEN** a prune of a chat file is in progress
- **WHEN** a new message for that chat is appended concurrently
- **THEN** the appended record is present after both finish

#### Scenario: Partial last line

- **GIVEN** a chat file whose last line was cut off without a newline
- **WHEN** the next message is appended and the file is read
- **THEN** the new record is on its own line and the malformed line is skipped

<!-- @trace
source: go-inbox-capture
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakefeed.go
  - contract-tests/harness/inbox.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_thread_test.go
  - contract-tests/inbox_todo_destination_test.go
-->