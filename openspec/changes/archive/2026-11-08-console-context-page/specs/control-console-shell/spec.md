## ADDED Requirements

### Requirement: Context list

The Context tool SHALL list, in order, an overview group with all memories and all sessions, the global context, the projects with an add control, and the chats. Each project SHALL show `可寫` when writable and `停用` when disabled. The chats SHALL be the union of allowed chats and chats that have memories or sessions, named by their allowed-chat label or otherwise their chat id, each with a summary of its memory and session counts. A search field SHALL filter projects and chats by name case-insensitively. The `section` query SHALL be `memories`, `sessions`, `global`, `project-<id>` or `chat-<chat_id>`, defaulting to `memories`.

#### Scenario: Chat with memories but not allowed

- **GIVEN** chat `-789` is not in the allowlist and has one memory
- **WHEN** the Context tool loads
- **THEN** `-789` appears in the chats group

#### Scenario: Search a chat

- **WHEN** the operator searches `工作`
- **THEN** only projects and chats whose names contain `工作` are listed

### Requirement: Project context

Selecting a project SHALL show its settings and its sessions, and SHALL NOT show a memory section. Toggling enabled and editing the path, aliases, description and system prompt SHALL call `PUT /api/projects/{id}` immediately and SHALL show that the change took effect; on failure the input SHALL remain and an error SHALL be shown. The path, aliases, description and system prompt SHALL use read-first rows. Deleting a project SHALL require confirmation in a dialog that names it.

#### Scenario: Edit description

- **WHEN** the operator edits a project's description and saves the row
- **THEN** `PUT /api/projects/{id}` is sent with the new description
- **AND** the row shows that the change took effect

#### Scenario: No project memory

- **WHEN** the operator selects a project
- **THEN** no memory section is shown

### Requirement: Writable confirmation

The writable control of a project SHALL explain that the agent can create, modify and delete files and run commands in that folder. Turning writable on SHALL require confirmation in a dialog that names the project and shows its path, and SHALL send `writable: true` only after confirmation. Turning writable off SHALL be sent without confirmation.

#### Scenario: Cancel enabling writable

- **WHEN** the operator turns writable on for `blog` and cancels the dialog
- **THEN** no request is sent and `blog` stays read-only

#### Scenario: Confirm enabling writable

- **WHEN** the operator turns writable on for `blog` and confirms
- **THEN** `PUT /api/projects/{id}` is sent with `writable: true`
- **AND** `blog` shows `可寫` in the list

### Requirement: Memory by context

The global context SHALL list memories without a chat id, and a chat context SHALL list the memories of that chat id, marking thread-scoped ones with their thread. Adding a memory from a context SHALL use that context as its scope: no chat id for global, the chat id for a chat. The all-memories overview SHALL show each memory's context and SHALL open that context when selected. Deleting a memory SHALL require confirmation.

#### Scenario: Add memory in a chat

- **GIVEN** the operator is viewing chat `-456`
- **WHEN** the operator adds a memory
- **THEN** the created memory has chat id `-456`

#### Scenario: Add global memory

- **GIVEN** the operator is viewing the global context
- **WHEN** the operator adds a memory
- **THEN** the created memory has no chat id

## MODIFIED Requirements

### Requirement: Top navigation bar

The control panel SHALL show a top bar on every tool containing, in order, the `telebrain` brand, the tool navigation, and a right-aligned group holding the status region and the brain indicator. The tool navigation SHALL list Overview, Calendar, Schedule, Context and Settings in that order, labelled `總覽`, `行事曆`, `排程`, `情境` and `設定`, and SHALL mark the active tool with `aria-current="page"`. The top bar SHALL NOT scroll with tool content. The brain indicator SHALL read `大腦 <agent> · <model>`. The top bar SHALL wrap its items rather than clip or overflow horizontally at narrow widths.

#### Scenario: Active tool is marked

- **WHEN** the operator selects the Schedule tool
- **THEN** the Schedule navigation item has `aria-current="page"`
- **AND** no other navigation item has `aria-current`

#### Scenario: Top bar stays while content scrolls

- **GIVEN** the Settings tool has content taller than the viewport
- **WHEN** the operator scrolls the content
- **THEN** the top bar stays at the same position

#### Scenario: Narrow window

- **WHEN** the panel is shown at a viewport width of 390 CSS pixels
- **THEN** every navigation item, the status region and the brain indicator remain reachable
- **AND** the document has no horizontal overflow

##### Example: brain indicator text

| Agent | Model | Text |
| ----- | ----- | ---- |
| `claude-code` | `sonnet-4.5` | `大腦 claude-code · sonnet-4.5` |
| `cursor` | null | `大腦 cursor · 預設模型` |
| null | null | `大腦未就緒` |

### Requirement: Navigation state lives in the URL

The panel SHALL record the active tool in the `view` query and the active inner section in the `section` query when switching tools or sections, without adding browser history entries. Opening a URL SHALL restore that tool and section. An unknown `view` SHALL resolve as if `view` were absent, and an unknown `section` SHALL show that tool's default section. Legacy `view` values SHALL resolve to their new location.

#### Scenario: Reload keeps the section

- **GIVEN** the Brain section of Settings is active
- **WHEN** the operator reloads the page
- **THEN** the Brain section of Settings is active

#### Scenario: Unknown section

- **WHEN** the operator opens `/?view=data&section=nope`
- **THEN** the all-memories context of the Context tool is visible

##### Example: legacy view values

| Input | Active tool | Active section |
| ----- | ----------- | -------------- |
| `/?view=status` | Overview | none |
| `/?view=logs` | Settings | Logs |
| `/?view=memory` | Context | all memories |
| `/?view=project` | Context | first project, or all memories when there is none |
| `/?view=session` | Context | all sessions |
| `/?view=data&section=memory` | Context | all memories |
| `/?view=data&section=session` | Context | all sessions |
| `/?view=data&section=project-999` | Context | all memories when project 999 does not exist |
| `/?view=template` | Schedule | none |

## REMOVED Requirements

### Requirement: Data tool groups stored records

**Reason**: The Data tool becomes the Context tool, organised by context instead of record type.
**Migration**: Use the Context tool; the former `memory`, `project` and `session` sections map to the contexts listed in "Navigation state lives in the URL".
