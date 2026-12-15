## ADDED Requirements

### Requirement: Mini App dismisses Advice with a reason

The Advice detail SHALL show a row of two text buttons of equal width, `已處理` and `不需要`, directly above its bottom bar, and the bottom bar SHALL no longer have the single dismiss button. Each SHALL send `POST /mini/api/inbox/advice/:id/dismiss` with the reason `handled` or `not_needed`, and on success leave the detail with the toast `已標為已處理` or `已標為不需要`.

#### Scenario: Mark as not needed on the phone

- **GIVEN** the detail of an open Advice
- **WHEN** the owner taps `不需要`
- **THEN** `POST /mini/api/inbox/advice/:id/dismiss` is sent with `{"reason":"not_needed"}` and the Advice leaves the list with the toast `已標為不需要`

#### Scenario: Bottom bar has both buttons

- **WHEN** the owner opens the detail of an open Advice
- **THEN** a row with `已處理` and `不需要` sits above the bottom bar and the bottom bar has no single dismiss button
