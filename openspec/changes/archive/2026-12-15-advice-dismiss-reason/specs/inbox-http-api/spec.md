## ADDED Requirements

### Requirement: Advice dismissal carries a reason

`POST /api/inbox/advice/{id}/dismiss` (and the same route of the Mini App) SHALL accept an optional JSON body `{"reason": "handled" | "not_needed"}`. With a reason the advice SHALL be dismissed and the reason recorded with the dismissal. Without a body, without `reason`, or with `reason` null the advice SHALL be dismissed as before with no reason. Any other `reason` value, or a body that is not JSON, SHALL return HTTP 400 and change nothing. While an add of the inbound source message with the highest message id owned by the advice is in progress, the request SHALL return HTTP 409 and change nothing. The other responses of the action SHALL NOT change.

#### Scenario: Dismiss as handled

- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"handled"}`
- **THEN** advice 20 is dismissed and its dismissal records the reason `handled`

#### Scenario: Dismiss without a body

- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with no body
- **THEN** advice 20 is dismissed and its dismissal has no reason

#### Scenario: Unknown reason is refused

- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"later"}`
- **THEN** the response is HTTP 400 and advice 20 is still listed

#### Scenario: Dismiss while its source is being added

- **GIVEN** the source message of advice 20 is being added to the todos
- **WHEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"not_needed"}`
- **THEN** the response is HTTP 409 and advice 20 is still listed with no `dismiss` record
