## MODIFIED Requirements

### Requirement: Advice kind can be changed

`POST /api/inbox/advice/{id}/kind` with `{kind}` equal to `action`, `fyi` or `track` SHALL change the stored kind of an open Advice; switching to `track` SHALL fill tracking as described in inbox-tracking and set the next reminder, and switching away from `track` SHALL clear the next reminder; switching an Advice linked to a todo to `track` SHALL answer 400 with `這則已轉待辦，請在待辦裡處理`; for an Advice that is not open it SHALL answer 400 with `這則建議已處理`, and any other kind value SHALL answer 400. Linking an Advice of any kind to a todo (console or Telegram add to todos, or the assistant's `mytodo_add` with `advice_id`) SHALL set its kind to `action` in the same transaction as writing `todo_ref`. Saving a memo for an Advice whose kind is `action` SHALL NOT dismiss it.

#### Scenario: Adding an informational Advice to todos makes it an action

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** it is added to todos
- **THEN** its kind becomes `action` and its `todo_ref` is set
- **AND** a memo saved for it afterwards does not dismiss it

#### Scenario: Owner switches the kind manually

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "action"}`
- **THEN** Advice 212 has kind `action` and stays open without a todo

#### Scenario: Unknown kind is rejected

- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "todo"}`
- **THEN** the API answers 400 and the kind is unchanged

#### Scenario: Owner switches an action to tracking

- **GIVEN** an open Advice 212 of kind `action` whose newest owned inbound record is from `王小明`
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "track"}`
- **THEN** Advice 212 has kind `track` with waiting_on `王小明`, waiting_for equal to its title, no due date, and a next reminder 48 hours later

#### Scenario: Adding tracked Advice to todos ends tracking

- **GIVEN** an open Advice 212 of kind `track`
- **WHEN** it is added to todos
- **THEN** its kind becomes `action` and it has no next reminder

#### Scenario: Advice with a todo cannot be tracked

- **GIVEN** open Advice 212 is linked to a todo
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "track"}`
- **THEN** the API answers 400 with `這則已轉待辦，請在待辦裡處理` and the kind is unchanged
