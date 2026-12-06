## ADDED Requirements

### Requirement: Brain proposes memo changes

`inbox_advice_propose` SHALL accept an optional `memo` object (title, content, tag, expires_at) that replaces the memo of the pending proposal, validated by the long-term memory rules. The proposal fingerprint SHALL include the memo. The console proposal box SHALL show a `記憶草稿` field with the current and proposed memo, and adopting the proposal SHALL replace the Advice memo; adopting SHALL NOT write a long-term memory.

#### Scenario: Discussion proposes a new expiry

- **GIVEN** Advice 212 with memo expiry `2026-12-12`
- **WHEN** the brain calls `inbox_advice_propose` with advice_id 212 and a memo whose expiry is `2026-12-13`
- **THEN** the proposal box shows the `記憶草稿` field with both expiries
- **AND** adopting it changes the Advice memo expiry to `2026-12-13` without adding a memory

### Requirement: Brain proposes a kind change

`inbox_advice_propose` SHALL accept an optional `kind` equal to `action` or `fyi`; the proposal fingerprint SHALL include it. The console proposal box SHALL show a `卡片類型` field with the current and proposed kind, and adopting the proposal SHALL change the Advice kind.

#### Scenario: Discussion proposes turning an informational Advice into an action

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** the brain calls `inbox_advice_propose` with advice_id 212 and kind `action`, and the owner adopts it
- **THEN** Advice 212 has kind `action`

### Requirement: Discussion sessions cannot write memories

Advice discussion sessions SHALL be offered every tool of the main chat except `memory_add`, `memory_update`, and `memory_remove`; `memory_list`, `memory_get`, and `memory_search` SHALL remain. A call to a withheld tool from a discussion session SHALL fail without writing.

#### Scenario: Discussion session does not see memory writes

- **WHEN** a new Advice discussion session lists the telebrain tools
- **THEN** `memory_add`, `memory_update`, and `memory_remove` are absent
- **AND** `memory_get` and `inbox_advice_propose` are present
