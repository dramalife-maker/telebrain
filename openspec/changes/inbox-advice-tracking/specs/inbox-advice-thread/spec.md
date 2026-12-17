## MODIFIED Requirements

### Requirement: Brain proposes a kind change

`inbox_advice_propose` SHALL accept an optional `kind` equal to `action`, `fyi` or `track`; the proposal fingerprint SHALL include it. The console proposal box SHALL show a `卡片類型` field with the current and proposed kind, and adopting the proposal SHALL change the Advice kind.

#### Scenario: Discussion proposes turning an informational Advice into an action

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** the brain calls `inbox_advice_propose` with advice_id 212 and kind `action`, and the owner adopts it
- **THEN** Advice 212 has kind `action`

#### Scenario: Discussion proposes tracking

- **GIVEN** an open Advice 212 of kind `action`
- **WHEN** the brain calls `inbox_advice_propose` with advice_id 212 and kind `track`, and the owner adopts it
- **THEN** Advice 212 has kind `track` with tracking filled as for a manual switch
