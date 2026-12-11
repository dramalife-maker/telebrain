## MODIFIED Requirements

### Requirement: Quick add todo

The Overview and Calendar tools SHALL show an Add Todo button at the bottom right above the runtime info label. It SHALL open a card with a form: a single-line title; a status choice of 未開始 or 進行中 (default 未開始) on the left and a type list (same options as the todo editor, default 一般) on the right; an optional start date-time and a due date that defaults to the selected day and may be cleared; an optional content area ten lines high; and Cancel and Add buttons. Add SHALL be disabled while the title is blank. Ctrl+Enter (Cmd+Enter on macOS) SHALL submit from any field, Enter SHALL NOT submit, and Escape SHALL close the card. Submitting SHALL send `title`, `content`, `status`, the type, `start_at` and `due_at` as entered. Closing SHALL keep the draft. On failure the card SHALL remain open, input SHALL remain and the API error SHALL be visible. When the chosen type defines params, the todo editor SHALL open for the new todo after it is created. Each day list SHALL also accept a new todo for that day from an inline input submitted with Enter, sent as `title`.

#### Scenario: Form submits all fields

- **WHEN** the operator types title `報價單`, chooses 進行中, keeps type 一般, keeps the due date, types content `記得附上運費` and presses Ctrl+Enter
- **THEN** the panel posts `title` `報價單`, `status` `doing`, `due_at` of the selected day and `content` `記得附上運費`

#### Scenario: Enter does not submit

- **WHEN** the operator presses Enter in the title field
- **THEN** nothing is posted

#### Scenario: Failure keeps the draft

- **GIVEN** posting a todo returns HTTP 400 with `error`
- **WHEN** the operator submits the quick add card
- **THEN** the card stays open with the typed fields and shows the error

#### Scenario: Type with params opens the editor

- **WHEN** the operator adds a todo whose type defines params
- **THEN** the todo editor opens for the new todo