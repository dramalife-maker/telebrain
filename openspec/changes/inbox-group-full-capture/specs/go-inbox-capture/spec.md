## MODIFIED Requirements

### Requirement: Inbox capture parity

The Go implementation SHALL map observed messages to inbox records as the Rust implementation does, SHALL apply separate DM and group whitelists with optional display labels, SHALL capture every message of a whitelisted group and mark the ones addressed to the operator, SHALL append inbound and operator outbound messages to one JSONL file per chat under the brain-relative inbox root with chat and topic names and media metadata, SHALL append each message identity only once, and SHALL prefix forwarded text messages to the bot with the FYR source label.

#### Scenario: Capture contract tests

- **WHEN** the batch-eight `inbox-capture`, `inbox-whitelist-labels` and `forward-fyr-label` contract tests run against the Go executable
- **THEN** they pass
