## ADDED Requirements

### Requirement: Three-step connector dialog

Adding or editing a todo connector in Settings SHALL use a centered dialog with three steps shown as a progress bar — `連線`, `對應欄位`, `試推與儲存` — and fixed `上一步`/`下一步` controls. The connection step SHALL ask for a name, the MCP URL and the access token with plain-language help and SHALL offer `連線並自動設定`, which reads the connector's tools and requests the AI suggestion. The mapping step SHALL let the operator choose the create tool from the fetched tool list, map each of the tool's input fields to a todo field (title, content, due, start), a fixed value, or `每筆待辦自行填寫`, choose each status value from a list when the tool schema enumerates them, and keep the update tool, external id path and raw argument templates under an `進階` section. Choosing `每筆待辦自行填寫` SHALL define a connector parameter in place with its label, default, required flag and options source, showing the cached options and a refresh control. The last step SHALL show a plain-language summary, warnings for parameters that will use defaults, a test push, a list of todo types to apply the connector to with an editable `給大腦的說明` for each, and an enable checkbox, and saving SHALL store the connector and update each chosen type's connector and instruction. When the AI suggestion fails, the mapping step SHALL start empty and remain operable through the same lists.

#### Scenario: AI fills the mapping

- **GIVEN** a fake MCP server with `create_task(title, due, notes, project)` and `list_projects`
- **WHEN** the operator enters the URL and token and chooses `連線並自動設定`
- **THEN** the mapping step shows `create_task` selected, title, due and notes mapped to the todo's title, due and content, and `project` as a per-todo parameter whose options source is `list_projects`

#### Scenario: Apply to a todo type with a drafted instruction

- **GIVEN** the mapping defines a required `project` parameter
- **WHEN** the operator reaches the last step and ticks the type `工作`
- **THEN** a drafted instruction for `工作` mentions choosing a project from the list and asking the operator when unsure, and saving stores it as that type's `ai_instruction` with this connector

#### Scenario: Suggestion fails

- **WHEN** the AI suggestion returns an error
- **THEN** the mapping step shows the fetched tools with empty mappings and the error, and the operator can still choose tools and fields from lists

### Requirement: AI suggestion proposes parameters and instructions

`POST /api/todo-connectors/suggest` SHALL, in addition to the tools and argument templates it returns today, return proposed per-todo parameters (name, label, description, required, default and an `options_source` when a listing tool fits), a field mapping for the create tool, a status mapping, and a drafted `給大腦的說明` built from the proposed parameters. For every parameter with an options source, the draft SHALL state that its value must be one of the options returned by `mytodo_type_list` for that todo type, that the brain must not look the options up with other tools or MCP servers, and that it fills the option value rather than the label. The suggestion SHALL keep running only on backends allowed for untrusted turns, as today.

#### Scenario: Listing tool becomes an options source

- **GIVEN** the tool list contains `create_task` with a `project` field and `list_projects`
- **WHEN** the suggestion runs
- **THEN** it proposes a `project` parameter whose `options_source.tool` is `list_projects`

#### Scenario: Draft names the only source of choices

- **WHEN** the suggestion drafts the instruction for a type using a `project` parameter with an options source
- **THEN** the draft says to pick `project` only from the `mytodo_type_list` options of that type, not to query other tools, and to fill the option value

## MODIFIED Requirements

### Requirement: Parameter editing in the settings page and console

The connector dialog SHALL let the operator define, edit and remove connector parameters in the mapping step as described by the three-step connector dialog, saved together with the connector. Each todo type in settings SHALL offer a `給大腦的說明` textarea limited to 1000 characters that saves the type's `ai_instruction`. The console todo editor dialog SHALL show one field per parameter of the connector resolved from the todo's current type, labeled by `label` with `*` when required, using `default` as placeholder and `description` as help text; a parameter with cached options SHALL be a select showing option labels and storing option values, keeping and showing the stored value when it is not among the options; and the dialog SHALL send the values as `params` when saving; it SHALL hide this section when no connector or no parameter applies. `POST /api/todos` and `PATCH /api/todos/{id}` SHALL accept `params` with the same merge and limit rules as `mytodo_update`, and todo responses SHALL include `params`.

#### Scenario: Edit a todo's parameter in the console

- **GIVEN** type `工作` routes to a connector with parameter `assignee` labeled `指派人`
- **WHEN** the operator opens a `工作` todo, enters `wynne` in `指派人 *` and saves
- **THEN** the todo's params contain `{"assignee":"wynne"}`

#### Scenario: No connector hides the section

- **WHEN** the operator opens a todo whose type routes to no connector and no default connector is set
- **THEN** the dialog shows no parameter fields

#### Scenario: Choose a project from cached options

- **GIVEN** type `工作` routes to a connector whose `project` parameter has cached options `工作 (p-1)` and `個人 (p-2)`
- **WHEN** the operator opens a `工作` todo, chooses `個人` and saves
- **THEN** the todo's params contain `{"project":"p-2"}`
