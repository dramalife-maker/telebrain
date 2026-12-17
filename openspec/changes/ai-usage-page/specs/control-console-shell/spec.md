## MODIFIED Requirements

### Requirement: Top navigation bar

The control panel SHALL show a top bar on every tool containing, in order, the `telebrain` brand, the tool navigation, and a right-aligned group holding the status region and the brain indicator. The tool navigation SHALL list Overview, Calendar, Inbox, Automation, Context, Usage and Settings in that order, labelled `總覽`, `行事曆`, `收件匣`, `自動化`, `情境`, `用量` and `設定`; the Inbox item SHALL show the pending count from `GET /api/inbox` as a badge when it is above zero and SHALL show no badge when it is zero or the inbox is not enabled; and SHALL mark the active tool with `aria-current="page"`. The top bar SHALL NOT scroll with tool content. The brain indicator SHALL read `大腦 <agent> · <model>`. The top bar SHALL wrap its items rather than clip or overflow horizontally at narrow widths.

#### Scenario: Active tool is marked

- **WHEN** the operator selects the Automation tool
- **THEN** the Automation navigation item has `aria-current="page"`
- **AND** no other navigation item has `aria-current`

#### Scenario: Usage sits between Context and Settings

- **WHEN** the control panel opens
- **THEN** the tool navigation reads `總覽`, `行事曆`, `收件匣`, `自動化`, `情境`, `用量`, `設定` in that order

#### Scenario: Usage tool is restored from the URL

- **WHEN** the operator opens `/?view=usage&section=30d`
- **THEN** the Usage tool is active with the `近 30 天` range selected
