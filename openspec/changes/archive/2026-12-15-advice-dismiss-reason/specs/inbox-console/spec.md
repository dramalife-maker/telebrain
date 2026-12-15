## MODIFIED Requirements

### Requirement: Dismiss and restore inbox items

`略過` on a candidate SHALL send the candidate dismiss request, remove the item from the list, select the next item and show the shared undo notice `已略過「<title>」` with `復原` for about 6 seconds. An advice SHALL instead offer two side-by-side buttons, `已處理` and `不需要`, in place of `略過`; each SHALL send the advice dismiss request with the reason `handled` or `not_needed`, remove the item from the list, select the next item and show the shared undo notice `已標為已處理「<title>」` or `已標為不需要「<title>」` with `復原` for about 6 seconds. `復原` SHALL send the matching restore request and put the item back. The notice countdown SHALL pause while focus is inside the notice and restart when focus leaves it.

#### Scenario: Undo a dismiss

- **WHEN** the operator dismisses candidate 1 and selects `復原`
- **THEN** the panel sends `POST /api/inbox/candidates/1/restore` and candidate 1 is listed again

#### Scenario: Mark an advice as handled and undo

- **WHEN** the operator selects `已處理` on advice 20
- **THEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"handled"}` and the notice reads `已標為已處理「<title>」`
- **WHEN** the operator selects `復原`
- **THEN** the panel sends `POST /api/inbox/advice/20/restore` and advice 20 is listed again

#### Scenario: Advice has no plain dismiss

- **WHEN** the operator opens the detail of an open advice
- **THEN** it shows `已處理` and `不需要` and no `略過`

#### Scenario: Focus keeps the notice

- **GIVEN** the undo notice is shown
- **WHEN** focus moves to `復原` and stays for 8 seconds
- **THEN** the notice is still shown
