## ADDED Requirements

### Requirement: Connector dialog navigation and dismissal

The connector dialog SHALL be an element with `role="dialog"` and `aria-modal="true"` titled `新增外部同步` when adding and `編輯外部同步：<name>` when editing, centered over the page; the sync interval, default connector and connector list SHALL stay on the page (the todo types a connector applies to are chosen in the dialog's last step) and the dialog SHALL NOT be rendered inline. Opening SHALL move focus to the name field, Tab SHALL stay within the dialog, and closing SHALL return focus to the control that opened it. A progress bar SHALL name the steps `連線`, `對應欄位` and `試推與儲存` and mark the current step with `aria-current="step"`; when adding, only visited steps SHALL be selectable, and when editing an existing connector every step SHALL be selectable. A fixed footer SHALL offer `上一步` from step 2 onward, `下一步` on steps 1 and 2 (`連線並自動設定` on step 1 of a connector that is not connected yet) and `儲存` on step 3. The last step SHALL summarize the connector, where an unset update tool reads `不更新` and an empty status reads `不同步`. A save error SHALL move to the step holding the offending field: template, placeholder, parameter and options source errors to step 2, name or URL errors to step 1, other errors stay on step 3. Closing by the close button, Escape or the backdrop while the form has unsaved changes SHALL first ask `放棄未儲存的變更？` in the shared confirmation dialog and SHALL stay open when cancelled. A successful save SHALL close the dialog and refresh the connector list.

#### Scenario: Add opens the dialog

- **WHEN** the operator selects `新增連接器`
- **THEN** a dialog titled `新增外部同步` opens on step `連線` with focus in the name field
- **AND** no connector editor is shown inline on the page

#### Scenario: Step 1 requires name and URL

- **GIVEN** the name field is empty
- **WHEN** the operator selects `連線並自動設定` on step `連線`
- **THEN** `必填` is shown next to the name field and the dialog stays on step `連線`

#### Scenario: Editing allows jumping to any step

- **WHEN** the operator opens an existing connector and selects `對應欄位` in the progress bar
- **THEN** the dialog shows step `對應欄位` with the four status fields

#### Scenario: Template error returns to the mapping step

- **WHEN** saving on step `試推與儲存` returns HTTP 400 naming an unknown placeholder
- **THEN** the dialog shows step `對應欄位` with the error next to the create tool

#### Scenario: Unsaved changes ask before closing

- **GIVEN** the operator has typed a URL and not saved
- **WHEN** the operator presses Escape
- **THEN** the confirmation `放棄未儲存的變更？` is shown and cancelling keeps the dialog open

#### Scenario: Summary shows defaults

- **GIVEN** no update tool and an empty `已取消` status
- **WHEN** the operator reaches step `試推與儲存`
- **THEN** the summary shows `不更新` for the update tool and `不同步` for `已取消`

## MODIFIED Requirements

### Requirement: External sync group in settings

The Settings tool SHALL list an `外部同步` group under the System heading after `待辦類型`. Its summary SHALL read `<n> 個連接器` or `尚未設定連接器`. Its detail SHALL show the sync interval in hours, the default connector select (`不同步` or a connector), the todo types each with a connector select (`不同步` or a connector), and the connector list with add, edit and delete. Changes SHALL call the APIs immediately, SHALL NOT count as unsaved edits, and SHALL NOT mark settings pending application. Adding or editing a connector SHALL open the three-step connector dialog defined by the todo-connector-params capability. `預覽參數` on its last step SHALL show the rendered templates. `試推一筆` SHALL first confirm in the shared dialog that a real item will be created on the external service, naming that a connector not saved yet is saved first without being enabled, then show the result and the external id or the error. Deleting a connector SHALL require confirmation naming it. The group SHALL be included in the settings search by its name and connector names.

#### Scenario: Test push asks first

- **WHEN** the operator selects `試推一筆`
- **THEN** a confirmation dialog states that a real item will be created
- **AND** no test-push request is sent until the operator confirms

#### Scenario: Pick a tool from the server

- **GIVEN** the server lists `create_task` with the input fields `name` and `project_id`
- **WHEN** the operator connects in the dialog and picks `create_task` as the create tool
- **THEN** the mapping step lists `name` and `project_id` as the tool's fields

#### Scenario: Test push saves a new connector first

- **GIVEN** a connector that is not saved yet
- **WHEN** the operator confirms `試推一筆`
- **THEN** the connector is created with `enabled` false and then the test push request is sent for it

#### Scenario: Template error stays editable

- **WHEN** saving returns HTTP 400 naming an unknown placeholder
- **THEN** the error is shown next to the template and the typed template is kept

### Requirement: AI fill in the connector editor

The connector dialog SHALL offer the AI suggestion on its connection step as `連線並自動設定`, and as `讓 AI 重新設定` on that step once the connector is connected or saved. It SHALL require the name and the MCP URL, showing `必填` next to an empty field without sending a request. When any of the create tool, create template, update tool, update template, id path, status or parameter fields already has a value, it SHALL first ask in the shared confirmation dialog whether to overwrite them. It SHALL read the tool list with `POST /api/todo-connectors/tools` and then send `POST /api/todo-connectors/suggest` with the form's URL, the token field when it is being entered, and the id of the connector being edited, disable the button and show `AI 分析中…` while waiting, then fill those fields and the `額外參數` cards from the response without saving, move to the mapping step, show `有 <n> 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理` when `n` required suggested parameters have no default, show `notes` as text, and show `儲存前請先用「試推一筆」確認外部編號路徑`. When reading the tool list fails the dialog SHALL stay on the connection step and show the error. When the suggestion fails the dialog SHALL move to the mapping step, show the error and leave every field unchanged (empty for a new connector) with the fetched tools still selectable. Filled values SHALL count as unsaved edits of the dialog only.

#### Scenario: Fill without saving

- **GIVEN** a new connector with name, URL and token entered
- **WHEN** the operator selects `連線並自動設定` and the suggestion succeeds
- **THEN** the create tool, templates, id path, status fields and parameter cards are filled and the mapping step is shown
- **AND** no create or update request for the connector is sent

#### Scenario: Ask before overwriting

- **GIVEN** the create tool field already contains `create_task`
- **WHEN** the operator selects `讓 AI 重新設定`
- **THEN** a confirmation dialog asks whether to overwrite and no suggest request is sent until confirmed

#### Scenario: Error keeps the form

- **WHEN** the suggest request returns HTTP 502 with `error`
- **THEN** the mapping step shows the error and every field keeps its previous value

#### Scenario: Required parameters without defaults are flagged

- **WHEN** the suggestion contains two required parameters with null defaults
- **THEN** the dialog shows `有 2 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理`

#### Scenario: Name and URL are required

- **GIVEN** the URL field is empty
- **WHEN** the operator selects `連線並自動設定`
- **THEN** `必填` is shown next to the URL field and no request is sent

## REMOVED Requirements

### Requirement: Connector editor as a step wizard in a side drawer

**Reason**: The five-step side drawer is replaced by the three-step centered connector dialog (todo-connector-params `Three-step connector dialog`); its navigation and dismissal rules continue in `Connector dialog navigation and dismissal`.

**Migration**: Use the three-step connector dialog.
