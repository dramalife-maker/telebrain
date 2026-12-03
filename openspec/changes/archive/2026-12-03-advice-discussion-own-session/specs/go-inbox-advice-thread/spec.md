## MODIFIED Requirements

### Requirement: Advice discussion parity

The Go implementation SHALL provide advice discussion with the same behavior and texts as the Rust implementation for these `inbox-advice-thread` Requirements: discussion membership and recording, brain draft proposals and answers through `inbox_advice_propose` and `inbox_advice_adopt_draft`, and brain dismissal through `inbox_advice_dismiss`. Sending a discussion message from the console, the advice thread API and the session that answers SHALL follow `inbox-advice-thread` and `advice-discussion-session` as changed by `advice-discussion-own-session`.

#### Scenario: Discussion contract tests

- **WHEN** `Test_Inbox_Advice_ThreadAndPropose` and `Test_Inbox_Advice_BrainDismiss` run against the Go executable
- **THEN** they pass
