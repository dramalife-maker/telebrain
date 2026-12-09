## MODIFIED Requirements

### Requirement: Todo editor dialog

Selecting a todo's title on the Overview or Calendar tool SHALL open a modal dialog titled `編輯待辦` without changing the todo's status. The dialog SHALL be laid out in two columns, falling back to one column (the right column below the left) when the viewport is narrower than 760 px. The left column SHALL contain, from top to bottom: a required title field; a status control of four segments `未開始`, `進行中`, `完成`, `取消` with the todo's status selected; a status line — for a doing todo `◐ <start> 開始・已進行 <duration>`, for a done todo `✓ <completed> 完成・從開始到完成 <duration>`, omitting the whole line when the needed start or completion time is missing or when the selected segment differs from the stored status, and no line for other statuses; a time group with one date-time field for the start and one date field for the due date, with the hint `改成「進行中」時，若沒填開始，會自動填入當下時間`; and a content group with a multi-line content field. The right column SHALL contain, from top to bottom: a type select listing `無類型` followed by the types from `GET /api/todo-types` in order; the parameter table required by "Parameter editing in the settings page and console"; and a read-only source line — `控制台`, `Telegram 聊天`, `收件匣候選` or `收件匣建議 #<id>`, omitted when the source is empty. Fields SHALL be prefilled from the todo; a start stored without a time SHALL show that date at 00:00, and a due date stored with a time SHALL show its date only. When no type exists the select SHALL show `無類型` only with a link to the Settings todo type group. Durations SHALL update every minute while the dialog is open. `儲存` SHALL send `PATCH /api/todos/{id}` with only the changed fields, using null for a cleared value: the status only when changed, `start_at` only when the start field was edited, and `due_at` only when the due date was edited (as a date without time); then close the dialog and refresh the lists. Saving with no changes SHALL close without a request. A blank title SHALL block saving with an error on the field. An API error SHALL keep the dialog open with every input kept and the `error` shown. `取消` and Escape SHALL close the dialog, asking `放棄修改？` first when a field has changed. Focus SHALL move into the dialog when it opens and return to the todo title when it closes.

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

- **WHEN** the operator selects a todo's status control in a list
- **THEN** the status changes and the editor does not open

#### Scenario: Source line

- **GIVEN** a todo with `source_type` `inbox_advice` and `advice_id` 56
- **WHEN** the editor opens
- **THEN** it shows `收件匣建議 #56`

#### Scenario: Doing todo shows when it started

- **GIVEN** a doing todo that started at `2026-12-02 09:30`, opened at `11:40`
- **WHEN** the editor opens
- **THEN** `進行中` is selected and the status line reads `◐ 12/2 09:30 開始・已進行 2 小時 10 分`

#### Scenario: Done todo shows when it was completed

- **GIVEN** a done todo that started at `12:45` and completed at `14:05` on `2026-12-02`
- **WHEN** the editor opens
- **THEN** the status line reads `✓ 12/2 14:05 完成・從開始到完成 1 小時 20 分`

#### Scenario: Change status in the editor

- **GIVEN** an open todo without a start
- **WHEN** the operator selects `進行中` and saves
- **THEN** the request contains `status` `doing` only, and reopening the editor shows the start the server filled in

#### Scenario: Status line hides while another status is selected

- **GIVEN** the editor is open for a doing todo showing its status line
- **WHEN** the operator selects `完成` before saving
- **THEN** the status line is hidden until the dialog is saved or the stored status is selected again

#### Scenario: Unchanged due date keeps its time

- **GIVEN** a todo whose due is `2026-12-05 18:00`
- **WHEN** the operator changes only the title and saves
- **THEN** the request has no `due_at` and the stored due keeps `18:00`
