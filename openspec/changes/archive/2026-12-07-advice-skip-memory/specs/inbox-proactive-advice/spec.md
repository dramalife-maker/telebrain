## ADDED Requirements

### Requirement: Initial analysis knows recently skipped Advice

The initial analysis prompt SHALL include, after the open suggestion list, the Advice the owner dismissed in the last 24 hours (at most 10, latest dismissal first) as untrusted reference data, sanitised like the open suggestion list. The prompt SHALL instruct the analyzer to decide `skip` when the new input only continues the same matter as a skipped Advice without a new request or a change of situation, and `suggest` only when there is one. A `duplicate_of` SHALL still only name an id of the open suggestion list; an id of a skipped Advice SHALL be rejected. Re-evaluation SHALL be unchanged.

#### Scenario: Skipped Advice is listed for the next analysis

- **GIVEN** Advice 30 was dismissed 2 hours ago and Advice 31 was dismissed 30 hours ago
- **WHEN** a new batch is analyzed
- **THEN** the prompt lists Advice 30 in the skipped block with the instruction to skip a mere continuation
- **AND** Advice 31 is not listed

#### Scenario: Duplicate of a skipped Advice is rejected

- **GIVEN** Advice 30 is only in the skipped list
- **WHEN** the analyzer returns decision `duplicate` with `duplicate_of` 30
- **THEN** the result is rejected as for an id outside the open suggestion list

#### Scenario: No skipped Advice adds no block

- **GIVEN** no Advice was dismissed in the last 24 hours
- **WHEN** a new batch is analyzed
- **THEN** the prompt has no skipped block