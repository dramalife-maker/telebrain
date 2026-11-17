## MODIFIED Requirements

### Requirement: Quick add todo

The Overview and Calendar tools SHALL show an Add Todo button at the bottom right above the runtime info label. It SHALL open a small card with a content input and date options for today, tomorrow, the selected day when it differs from both, and no date. The option matching the selected day SHALL be chosen by default. Enter SHALL submit, Shift+Enter SHALL insert a line break and Escape SHALL close the card. Submitting SHALL send the first non-blank line, trimmed, as `title` and the remaining lines, trimmed, as `content`. Closing SHALL keep the draft. On failure the card SHALL remain open, input SHALL remain and the API error SHALL be visible. Each day list SHALL also accept a new todo for that day from an inline input submitted with Enter, sent as `title`.

#### Scenario: First line becomes the title

- **WHEN** the operator types `報價單` then Shift+Enter then `記得附上運費` and presses Enter
- **THEN** the panel posts `title` `報價單` and `content` `記得附上運費`

#### Scenario: Failure keeps the draft

- **GIVEN** posting a todo returns HTTP 400 with `error`
- **WHEN** the operator submits the quick add card
- **THEN** the card stays open with the typed text and shows the error

## ADDED Requirements

### Requirement: Todo row details

Every todo row on the Overview and Calendar tools SHALL show the todo's display title, its type name as a label when it has a type, and `M/D 開始` when it has a `start_date`, with ` HH:MM` appended when it has a `start_time`. The title SHALL be inserted as text. A row whose todo has a non-empty `content` SHALL show a body indicator. The start label SHALL NOT change the row's position, group or order.

#### Scenario: Row shows type and start

- **GIVEN** an open todo with title `報價單`, type `工作` and `start_at` `2026-11-20 14:00`
- **WHEN** the Calendar tool shows its day
- **THEN** the row shows `報價單`, the label `工作` and `11/20 14:00 開始`

#### Scenario: Legacy todo row

- **GIVEN** a todo with no title and content `買牛奶`
- **WHEN** it is listed
- **THEN** the row shows `買牛奶`

---
### Requirement: Todo editor dialog

Selecting a todo's title on the Overview or Calendar tool SHALL open a modal dialog titled `編輯待辦` without changing the todo's status. The dialog SHALL contain a required title field, a multi-line content field, a type select listing `無類型` followed by the types from `GET /api/todo-types` in order, a start date with an optional time, and a due date with an optional time, prefilled from the todo. When no type exists the select SHALL show `無類型` only with a link to the Settings todo type group. The dialog SHALL show read-only lines for the source — `控制台`, `Telegram 聊天`, `收件匣候選` or `收件匣建議 #<id>`, omitted when the source is empty — and `完成於 <time>` in `scheduler.timezone` when `completed_at` is set. `儲存` SHALL send `PATCH /api/todos/{id}` with only the changed fields, using null for a cleared value, then close the dialog and refresh the lists; saving with no changes SHALL close without a request. A blank title SHALL block saving with an error on the field. An API error SHALL keep the dialog open with every input kept and the `error` shown. A time without its date SHALL block saving with an error on that field. `取消` and Escape SHALL close the dialog, asking `放棄修改？` first when a field has changed. Focus SHALL move into the dialog when it opens and return to the todo title when it closes.

#### Scenario: Edit title and type

- **GIVEN** an open todo 7 with title `報價單` and no type, and a type `工作` with id 1
- **WHEN** the operator opens it, changes the title to `報價單（新版）`, chooses `工作` and saves
- **THEN** the panel sends `PATCH /api/todos/7` with `title` `報價單（新版）` and `type_id` 1 only

#### Scenario: Clear the due date

- **GIVEN** a todo with due date `2026-11-18`
- **WHEN** the operator clears the due date and saves
- **THEN** the request contains `due_at` null

#### Scenario: Server rejects start after due

- **GIVEN** saving returns HTTP 400 with `error`
- **WHEN** the operator saves
- **THEN** the dialog stays open with the inputs kept and the error shown

#### Scenario: Discard confirmation

- **GIVEN** the operator changed the title in the dialog
- **WHEN** the operator presses Escape
- **THEN** the panel asks `放棄修改？` before closing

#### Scenario: Status control does not open the editor

- **WHEN** the operator selects a todo's status control
- **THEN** the status changes and the editor does not open

#### Scenario: Source line

- **GIVEN** a todo with `source_type` `inbox_advice` and `advice_id` 56
- **WHEN** the editor opens
- **THEN** it shows `收件匣建議 #56`