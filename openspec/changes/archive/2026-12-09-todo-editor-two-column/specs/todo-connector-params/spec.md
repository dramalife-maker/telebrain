## MODIFIED Requirements

### Requirement: Parameter editing in the settings page and console

The connector dialog SHALL let the operator define, edit and remove connector parameters in the mapping step as described by the three-step connector dialog, saved together with the connector. Each todo type in settings SHALL offer a `給大腦的說明` textarea limited to 1000 characters that saves the type's `ai_instruction`. The console todo editor dialog SHALL always show a parameter table with the columns `key` and `value`. It SHALL list first one row per parameter of the connector resolved from the todo's current type, showing the raw key (not translated; `label` and `description` as the key's tooltip) with `*` when required and `default` as the value placeholder; these keys SHALL NOT be renamed or removed. It SHALL then list every other key stored in the todo's params as a row whose key is an editable input with a trash icon button that removes the row; an `新增參數` button with the plus icon SHALL add such a row. A connector parameter with cached options SHALL be a select showing option labels and storing option values, keeping and showing the stored value when it is not among the options. A `看 JSON` toggle SHALL show the params as they would be saved. Clearing a value SHALL remove that key when saving. When the type changes, rows of keys the new connector does not define SHALL stay as editable rows with their values. On saving the dialog SHALL send the changed keys as `params` (an empty string for a removed or cleared key), and a blank or duplicate key SHALL block saving with an error on the table. `POST /api/todos` and `PATCH /api/todos/{id}` SHALL accept `params` with the same merge and limit rules as `mytodo_update`, and todo responses SHALL include `params`.

#### Scenario: Edit a todo's parameter in the console

- **GIVEN** type `工作` routes to a connector with parameter `assignee` labeled `指派人`
- **WHEN** the operator opens a `工作` todo, enters `wynne` in the row `assignee *` and saves
- **THEN** the todo's params contain `{"assignee":"wynne"}`

#### Scenario: No connector still shows stored params

- **GIVEN** a todo with params `{"ticket_url":"https://notion.so/abc"}` whose type routes to no connector and no default connector is set
- **WHEN** the operator opens it
- **THEN** the parameter table shows the row `ticket_url` with its value, removable, and an `新增參數` button

#### Scenario: Choose a project from cached options

- **GIVEN** type `工作` routes to a connector whose `project` parameter has cached options `工作 (p-1)` and `個人 (p-2)`
- **WHEN** the operator opens a `工作` todo, chooses `個人` and saves
- **THEN** the todo's params contain `{"project":"p-2"}`

#### Scenario: Remove an extra key

- **GIVEN** a todo with params `{"ticket_url":"x","assignee":"wynne"}` whose connector defines only `assignee`
- **WHEN** the operator removes the `ticket_url` row and saves
- **THEN** the request sends `params` `{"ticket_url":""}` and the stored params are `{"assignee":"wynne"}`

#### Scenario: Duplicate key blocks saving

- **WHEN** the operator adds a row with key `assignee` while `assignee` is already listed and saves
- **THEN** saving is blocked with an error on the parameter table
