## MODIFIED Requirements

### Requirement: Initial analysis knows recently skipped Advice

The initial analysis prompt SHALL include, after the open suggestion list, the Advice the owner dismissed in the last 24 hours (at most 10, latest dismissal first) as untrusted reference data, sanitised like the open suggestion list. Each listed Advice SHALL carry the reason of its dismissal right after its id: `handled` or `not_needed` when the newest of its dismiss, restore and memo decision records is a dismiss with that reason, and `unknown` otherwise. The prompt SHALL describe the three reasons and instruct the analyzer: for a `not_needed` or `unknown` Advice, to decide `skip` when the new input only continues the same matter without a new request or a change of situation, and `suggest` only when there is one; for a `handled` Advice, to decide `skip` when the new input only thanks, confirms or acknowledges how it was handled, and `suggest` when it raises a new request, a new question or a problem with how it was handled. A `duplicate_of` SHALL still only name an id of the open suggestion list; an id of a skipped Advice SHALL be rejected. Re-evaluation SHALL be unchanged.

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

#### Scenario: Skipped Advice carries the reason of its dismissal

- **GIVEN** Advice 31 was dismissed as `handled`, Advice 32 was dismissed as `handled`, restored and dismissed again as `not_needed`, and Advice 33 was dismissed without a reason, all within 24 hours
- **WHEN** a new batch is analyzed
- **THEN** the skipped block lists Advice 31 as `handled`, Advice 32 as `not_needed` and Advice 33 as `unknown`
- **AND** the block states the rule for `handled` separately from the rule for `not_needed` and `unknown`
- **AND** the lines of the open suggestion list carry no reason
