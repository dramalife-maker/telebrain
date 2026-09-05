## ADDED Requirements

### Requirement: Capture is driven by the live user-client receive loop

Inbox JSONL capture for production traffic SHALL be driven by the long-lived user-client receive loop when a valid session exists. Pure capture helpers remain responsible for gating and append; the receive loop SHALL NOT bypass whitelist or group mention-or-reply rules.

#### Scenario: Receive loop respects empty whitelist

- **WHEN** the DM whitelist is empty
- **AND** the receive loop observes a private message
- **THEN** no DM JSONL row is appended

#### Scenario: Receive loop uses existing append path

- **WHEN** an eligible update passes session, whitelist, and group gates
- **THEN** the row is stored via the same per-chat JSONL append contract used by unit-tested capture helpers
