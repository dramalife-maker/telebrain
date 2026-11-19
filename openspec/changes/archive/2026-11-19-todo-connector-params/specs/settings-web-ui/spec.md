## MODIFIED Requirements

### Requirement: AI fill in the connector editor

The connector editor SHALL show `讓 AI 幫我填` next to the tool list action. It SHALL require the MCP URL field, showing `請先填寫 MCP 網址` without sending a request when it is empty. When any of the create tool, create template, update tool, update template, id path, status or parameter fields already has a value, it SHALL first ask in the shared confirmation dialog whether to overwrite them. It SHALL send `POST /api/todo-connectors/suggest` with the form's URL, the token field when it is being entered, and the id of the connector being edited, disable itself and show `AI 分析中…` while waiting, then fill those fields and the `額外參數` rows from the response without saving, show `有 <n> 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理` when `n` required suggested parameters have no default, show `notes` as text, and show `儲存前請先用「試推一筆」確認外部編號路徑`. An error response SHALL show its `error` and leave the fields unchanged. Filled values SHALL count as unsaved edits of the connector form only.

#### Scenario: Fill without saving

- **GIVEN** a new connector with only URL and token entered
- **WHEN** the operator selects `讓 AI 幫我填` and the suggestion succeeds
- **THEN** the create tool, templates, id path, status fields and parameter rows are filled
- **AND** no create or update request for the connector is sent

#### Scenario: Ask before overwriting

- **GIVEN** the create tool field already contains `create_task`
- **WHEN** the operator selects `讓 AI 幫我填`
- **THEN** a confirmation dialog asks whether to overwrite and no suggest request is sent until confirmed

#### Scenario: Error keeps the form

- **WHEN** the suggest request returns HTTP 502 with `error`
- **THEN** the error is shown and every field keeps its previous value

#### Scenario: Required parameters without defaults are flagged

- **WHEN** the suggestion contains two required parameters with null defaults
- **THEN** the editor shows `有 2 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理`
