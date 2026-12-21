## ADDED Requirements

### Requirement: Whitelisted group messages are all captured

For group chats on the group whitelist, the system SHALL append every message to inbox JSONL, whether or not it mentions or replies to the logged-in user, and SHALL record `"group": true` on the row. A message of someone else that mentions the logged-in user (username or text mention), replies to a message authored by that user, or contains one of the owner aliases SHALL keep its `to_owner` mark (`mention`, then `reply`, then `alias`); any other inbound group message SHALL have no `to_owner`. Direct messages on the DM whitelist SHALL be captured as before and SHALL NOT carry `group`.

#### Scenario: Group @mention is captured and marked

- **WHEN** a whitelisted group message contains an @mention of the logged-in user
- **THEN** the message is appended to that group's inbox JSONL with `group` true and `to_owner.kind` `mention`

#### Scenario: Group reply-to-operator is captured and marked

- **WHEN** a whitelisted group message replies to a message previously sent by the logged-in user
- **THEN** the message is appended with `to_owner.kind` `reply`

#### Scenario: Group message without mention or reply is captured unmarked

- **WHEN** a whitelisted group message neither mentions nor replies to the logged-in user and holds no owner alias
- **THEN** the message is appended to that group's inbox JSONL with `group` true and no `to_owner`

#### Scenario: Group not on the whitelist stays out

- **WHEN** a group that is not on the group whitelist receives any message
- **THEN** nothing is appended

## MODIFIED Requirements

### Requirement: Capture is driven by the live user-client receive loop

Inbox JSONL capture for production traffic SHALL be driven by the long-lived user-client receive loop when a valid session exists. Pure capture helpers remain responsible for gating and append; the receive loop SHALL NOT bypass the whitelist rules.

#### Scenario: Receive loop respects empty whitelist

- **WHEN** the DM whitelist is empty
- **AND** the receive loop observes a private message
- **THEN** no DM JSONL row is appended

#### Scenario: Receive loop uses existing append path

- **WHEN** an eligible update passes session and whitelist gates
- **THEN** the row is stored via the same per-chat JSONL append contract used by unit-tested capture helpers

## REMOVED Requirements

### Requirement: Group messages require mention of or reply to the operator

**Reason**: The owner wants every message of a whitelisted group kept, both as background and to catch matters that concern him without naming him.
**Migration**: Replaced by "Whitelisted group messages are all captured"; downstream tells addressed messages apart by `to_owner`.
