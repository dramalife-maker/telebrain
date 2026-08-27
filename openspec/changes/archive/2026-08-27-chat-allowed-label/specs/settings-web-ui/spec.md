## ADDED Requirements

### Requirement: Allowed-chat rows can be labeled in the settings UI

The settings page's allowed-chat list SHALL show an optional label text input alongside each chat id, bound to that row's `label`. Saving the settings form SHALL include each row's label in the submitted config. A blank label input SHALL be submitted as no label rather than an empty string.

#### Scenario: Operator adds a label to an allowed chat

- **WHEN** the operator types `工程群` into the label field of an allowed-chat row and saves
- **THEN** the saved config's `chat_allowed` entry for that chat id includes label `工程群`

#### Scenario: Blank label saves as no label

- **WHEN** the operator leaves a row's label field blank and saves
- **THEN** the saved config's `chat_allowed` entry for that chat id has no label

### Requirement: Desktop memory list shows the chat label when known

The desktop memory list SHALL display, for each thread-scoped memory row, the label of its `chat_id` when that chat id has a non-empty label in `chat_allowed`; otherwise it SHALL display the numeric chat id (and thread id) as before this change. Global memory rows SHALL be displayed exactly as before this change.

#### Scenario: Known chat id displays its label

- **GIVEN** a `chat_allowed` entry for chat id `-100` with label `工程群`
- **WHEN** the desktop memory list renders a memory row scoped to chat `-100`
- **THEN** the row displays `工程群` instead of `-100`

#### Scenario: Unknown chat id falls back to the numeric id

- **GIVEN** no `chat_allowed` entry exists for chat id `-200`
- **WHEN** the desktop memory list renders a memory row scoped to chat `-200`
- **THEN** the row displays `-200`

#### Scenario: Global memory display is unaffected

- **WHEN** the desktop memory list renders a global memory row
- **THEN** the row is displayed the same as before this change, without a chat label
