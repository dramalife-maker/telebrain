## MODIFIED Requirements

### Requirement: Status edits are throttled

The system SHALL NOT apply status `edit` calls for the live-status placeholder more often than once per 2 seconds. The system SHALL NOT send an `edit` when the rendered status text is unchanged from the last successfully applied or last attempted identical text. A failed status `edit` SHALL be logged and SHALL NOT abort the in-flight `prompt()`.

#### Scenario: Rapid events do not flood edits

- **WHEN** multiple thought or tool updates arrive within a 2-second window
- **THEN** at most one status `edit` is performed inside that window for the placeholder

#### Scenario: Identical status text is not re-edited

- **WHEN** a new event would render the same status text already shown on the placeholder
- **THEN** the system does not call `edit` solely for that unchanged text

#### Scenario: Status edit failure does not abort the turn

- **WHEN** a live-status `edit` fails with a chat adapter error
- **THEN** the turn continues waiting on `prompt()` and later may still apply a final reply edit
