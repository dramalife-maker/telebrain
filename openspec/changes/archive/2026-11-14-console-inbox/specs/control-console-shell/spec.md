## MODIFIED Requirements

### Requirement: Top navigation bar

The control panel SHALL show a top bar on every tool containing, in order, the `telebrain` brand, the tool navigation, and a right-aligned group holding the status region and the brain indicator. The tool navigation SHALL list Overview, Calendar, Inbox, Schedule, Context and Settings in that order, labelled `總覽`, `行事曆`, `收件匣`, `排程`, `情境` and `設定`; the Inbox item SHALL show the pending count from `GET /api/inbox` as a badge when it is above zero and SHALL show no badge when it is zero or the inbox is not enabled; and SHALL mark the active tool with `aria-current="page"`. The top bar SHALL NOT scroll with tool content. The brain indicator SHALL read `大腦 <agent> · <model>`. The top bar SHALL wrap its items rather than clip or overflow horizontally at narrow widths.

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

#### Scenario: Inbox badge

- **GIVEN** `GET /api/inbox` returns `pending_count` 3
- **WHEN** any tool is shown
- **THEN** the Inbox navigation item shows `3`

