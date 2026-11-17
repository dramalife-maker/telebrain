## ADDED Requirements

### Requirement: External sync group in settings

The Settings tool SHALL list an `外部同步` group under the System heading after `待辦類型`. Its summary SHALL read `<n> 個連接器` or `尚未設定連接器`. Its detail SHALL show the sync interval in hours, the default connector select (`不同步` or a connector), the todo types each with a connector select (`不同步` or a connector), and the connector list with add, edit and delete. Changes SHALL call the APIs immediately, SHALL NOT count as unsaved edits, and SHALL NOT mark settings pending application. The connector editor SHALL contain name, enabled, URL, a token shown as `••••` with its hint and a replace control, create tool, create argument template, external id path, update tool, update argument template, and a status value for each of `未開始`, `進行中`, `已完成` and `已取消` where an empty value means `不同步`. `讀取工具清單` SHALL list the server's tools so that selecting one fills the tool name and shows its input schema. `預覽參數` SHALL show the rendered templates. `試推一筆` SHALL first confirm in the shared dialog that a real item will be created on the external service, then show the result and the external id or the error. `套用 notion-reporter 範本` SHALL fill the tools, templates, id path and status values for notion-reporter, leaving the URL and token unchanged. Deleting a connector SHALL require confirmation naming it. The group SHALL be included in the settings search by its name and connector names.

#### Scenario: Test push asks first

- **WHEN** the operator selects `試推一筆`
- **THEN** a confirmation dialog states that a real item will be created
- **AND** no test-push request is sent until the operator confirms

#### Scenario: Pick a tool from the server

- **GIVEN** the server lists `create_task`
- **WHEN** the operator selects `讀取工具清單` and picks `create_task` for create
- **THEN** the create tool field contains `create_task` and its input schema is shown

#### Scenario: Apply the notion-reporter preset

- **WHEN** the operator applies the notion-reporter preset to a connector with a URL
- **THEN** the create tool is `create_task`, the update tool is `update_task`, and the URL is unchanged

#### Scenario: Template error stays editable

- **WHEN** saving returns HTTP 400 naming an unknown placeholder
- **THEN** the error is shown next to the template and the typed template is kept