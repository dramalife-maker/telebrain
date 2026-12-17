## MODIFIED Requirements

### Requirement: Brain proposes a kind change

`inbox_advice_propose` SHALL accept an optional `kind` equal to `action`, `fyi` or `track`; the proposal fingerprint SHALL include it. The console proposal box SHALL show a `卡片類型` field with the current and proposed kind, and adopting the proposal SHALL change the Advice kind, its tracking and its next reminder in the same transaction as the rest of the proposal; adopting a kind other than `track` SHALL clear the next reminder. Adopting kind `track` for an Advice linked to a todo SHALL be refused with `這則已轉待辦，請在待辦裡處理`, leaving the Advice and the proposal as they were.

#### Scenario: Discussion proposes turning an informational Advice into an action

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** the brain calls `inbox_advice_propose` with advice_id 212 and kind `action`, and the owner adopts it
- **THEN** Advice 212 has kind `action`

#### Scenario: Discussion proposes tracking

- **GIVEN** an open Advice 212 of kind `action`
- **WHEN** the brain calls `inbox_advice_propose` with advice_id 212 and kind `track`, and the owner adopts it
- **THEN** Advice 212 has kind `track` with tracking filled as for a manual switch

#### Scenario: Adopting tracking for an Advice with a todo is refused

- **GIVEN** open Advice 212 is linked to a todo and has a proposal with kind `track`
- **WHEN** the owner adopts it
- **THEN** the answer is `這則已轉待辦，請在待辦裡處理` and nothing of the proposal is applied
