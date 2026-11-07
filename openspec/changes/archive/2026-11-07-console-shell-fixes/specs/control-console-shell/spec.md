## ADDED Requirements

### Requirement: Console status text contrast

Status text in the control panel SHALL have a contrast ratio of at least 4.5:1 against its background. The token `--warn` SHALL be used only for non-text marks such as dots and calendar markers. The status region pills SHALL take their colors from `--pending-bg`, `--pending-text`, `--dirty-bg` and `--dirty-text`.

#### Scenario: Unsaved edits text on the page action row

- **GIVEN** settings have unsaved edits
- **WHEN** the Settings tool is visible
- **THEN** the settings state text resolves to `#7C2D12` on `#FFFFFF`

#### Scenario: Status pills follow their tokens

- **GIVEN** the root element overrides `--pending-bg` with another color
- **WHEN** the status region shows `已儲存待套用`
- **THEN** the pill background resolves to the overriding color

### Requirement: Model selects use the monospace font

Every model select in the control panel SHALL use the monospace font stack, including the Brain section, the Agent rows and the schedule drawer.

#### Scenario: Model selects are monospace

- **WHEN** the Brain section, an Agent row and the schedule drawer are visible
- **THEN** each model select resolves its font family to `"JetBrains Mono", Consolas, monospace`

### Requirement: Scrolling respects reduced motion

Scrolling triggered by the control panel SHALL be animated only when the operator's system reports `prefers-reduced-motion: no-preference`.

#### Scenario: Add todo with reduced motion

- **GIVEN** the operator's system requests reduced motion
- **WHEN** the operator opens the add todo form from the page action row
- **THEN** the page scrolls the input into view with behavior `auto`
