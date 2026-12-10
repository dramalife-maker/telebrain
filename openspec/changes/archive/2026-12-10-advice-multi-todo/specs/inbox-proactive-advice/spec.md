## ADDED Requirements

### Requirement: An Advice can have several todos

An Advice SHALL be linkable to any number of todos, and a todo to at most one Advice. `mytodo_add` with `advice_id` SHALL link the new todo even when the Advice already has todos. `mytodo_update` SHALL accept `advice_id`: a number links the todo to that Advice (unlinking it from its previous one), an empty string unlinks it, and omitting it changes nothing; an unknown Advice SHALL be answered `找不到建議 #<id>`. After any link, unlink or todo status change, the affected Advice SHALL be re-evaluated: an open Advice with links whose todos are all done or cancelled SHALL be resolved by todo; an Advice resolved by todo SHALL reopen when it has no link or any linked todo is not closed; a dismissed Advice or one resolved otherwise SHALL keep its state. An open Advice with at least one link SHALL be listed as added to todos and SHALL show every linked todo id.

#### Scenario: Two todos for one Advice

- **GIVEN** Advice 20 is linked to todo 12
- **WHEN** `mytodo_add` creates todo 15 with `advice_id` 20
- **THEN** Advice 20 shows `已轉待辦 #12、#15`

#### Scenario: Resolved only when all todos are closed

- **GIVEN** Advice 20 is linked to todos 12 and 15
- **WHEN** todo 12 is completed
- **THEN** Advice 20 stays open
- **AND** when todo 15 is cancelled, Advice 20 is resolved by todo

#### Scenario: Reopening a todo reopens the Advice

- **GIVEN** Advice 20 was resolved by its todos 12 and 15
- **WHEN** todo 15 is set back to open
- **THEN** Advice 20 is open again

#### Scenario: Moving a todo to another Advice

- **GIVEN** todo 15 is the only todo of Advice 20, and Advice 21 has none
- **WHEN** `mytodo_update` sets `advice_id` 21 on todo 15
- **THEN** Advice 21 shows `已轉待辦 #15` and Advice 20 is pending again

#### Scenario: Unlinking

- **WHEN** `mytodo_update` sets `advice_id` to an empty string on todo 15
- **THEN** todo 15 has no Advice and its previous Advice is re-evaluated