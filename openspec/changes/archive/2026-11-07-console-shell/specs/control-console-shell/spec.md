## ADDED Requirements

### Requirement: Top navigation bar

The control panel SHALL show a top bar on every tool containing, in order, the `telebrain` brand, the tool navigation, and a right-aligned group holding the status region and the brain indicator. The tool navigation SHALL list Overview, Calendar, Schedule, Data and Settings in that order, labelled `總覽`, `行事曆`, `排程`, `資料` and `設定`, and SHALL mark the active tool with `aria-current="page"`. The top bar SHALL NOT scroll with tool content. The brain indicator SHALL read `大腦 <agent> · <model>`. The top bar SHALL wrap its items rather than clip or overflow horizontally at narrow widths.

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

### Requirement: Console design tokens

The control panel SHALL define its colors, radii and type scale as CSS custom properties with the values below and SHALL use them for shared controls. Body text SHALL use the font stack `Inter, "Noto Sans TC", "Microsoft JhengHei", sans-serif` and IDs, paths, model names and logs SHALL use `"JetBrains Mono", Consolas, monospace`. The page SHALL NOT request fonts or other resources from any external origin. Text size SHALL NOT be below 12px. Every focusable control SHALL show a `2px solid #2449D8` focus outline with a 2px offset on `:focus-visible`. Animations and transitions SHALL apply only under `@media (prefers-reduced-motion: no-preference)`.

#### Scenario: Tokens are defined

- **WHEN** the page is loaded
- **THEN** the root element resolves `--bg` to `#F7F7F5`, `--accent` to `#2449D8` and `--primary` to `#18181B`

#### Scenario: No external requests

- **WHEN** the page loads on any tool
- **THEN** every request the page issues targets its own origin

#### Scenario: Reduced motion

- **GIVEN** the operator's system requests reduced motion
- **WHEN** the operator hovers a button
- **THEN** no transition runs

##### Example: color tokens

| Token | Value | Use |
| ----- | ----- | --- |
| `--bg` | `#F7F7F5` | page background |
| `--surface` | `#FFFFFF` | cards, list columns, top bar |
| `--nav` | `#EFEFEC` | secondary sidebar |
| `--text` | `#18181B` | primary text |
| `--muted` | `#3F3F46` | secondary text |
| `--subtle` | `#52525B` | captions |
| `--border` | `#E4E4E7` | borders |
| `--divider` | `#F4F4F5` | dividers |
| `--input-border` | `#D4D4D8` | input borders |
| `--accent` | `#2449D8` | accent, links, selection |
| `--accent-hover` | `#1A36A6` | accent hover |
| `--selected` | `#EEF2FF` | selected background |
| `--primary` | `#18181B` | primary button background |
| `--success` | `#15803D` | success, immediate effect |
| `--danger` | `#B42318` | danger, error, overdue |

##### Example: radius tokens

| Token | Value | Use |
| ----- | ----- | --- |
| `--radius-button` | `6px` | buttons |
| `--radius-input` | `8px` | inputs, cards |
| `--radius-panel` | `10px` | panels |
| `--radius-dialog` | `12px` | dialogs |
| `--radius-pill` | `999px` | pills |

##### Example: type scale

| Use | Size |
| --- | ---- |
| page title | 22px |
| column title | 18px |
| body | 14px |
| secondary | 13px |
| smallest | 12px |

### Requirement: Runtime info label

The control panel SHALL show a fixed label at the bottom-right corner on every tool reading `v<version> · 已運行 <uptime>`, using `version` and `uptime_seconds` from `GET /api/status`. The uptime text SHALL follow the example table: under one minute it SHALL read `不到 1 分鐘`, and otherwise it SHALL show the largest non-zero unit among days, hours and minutes, followed by the next smaller unit when that largest unit is days or hours. The label SHALL stay hidden until the first successful status response and SHALL keep its last values while status requests fail. The label SHALL NOT be a live region. The schedule drawer SHALL cover the label while open.

#### Scenario: Label on another tool

- **GIVEN** the Schedule tool is active
- **WHEN** `GET /api/status` returns version `0.9.3` and `uptime_seconds` of `273600`
- **THEN** the label reads `v0.9.3 · 已運行 3 天 4 小時`

#### Scenario: Service becomes unreachable

- **GIVEN** the label shows version `0.9.3`
- **WHEN** a status request fails
- **THEN** the label still shows version `0.9.3`

##### Example: uptime text

| `uptime_seconds` | Text |
| ---------------- | ---- |
| `0` | `不到 1 分鐘` |
| `59` | `不到 1 分鐘` |
| `60` | `1 分` |
| `720` | `12 分` |
| `3600` | `1 小時 0 分` |
| `15120` | `4 小時 12 分` |
| `86400` | `1 天 0 小時` |
| `273600` | `3 天 4 小時` |

### Requirement: List-detail layout

The control panel SHALL provide a list-detail layout with a list column and a detail column. The Data tool and the Settings tool SHALL present their inner navigation in the list column and their active section in the detail column. At viewport widths of 800 CSS pixels or more the columns SHALL sit side by side and SHALL scroll independently. Below 800 CSS pixels the list column SHALL stack above the detail column and both SHALL scroll together.

#### Scenario: Wide window scrolls columns independently

- **GIVEN** the viewport width is 1440 CSS pixels
- **AND** the Settings tool shows a section taller than the viewport
- **WHEN** the operator scrolls the detail column
- **THEN** the list column stays at the same position

#### Scenario: Narrow window stacks

- **WHEN** the Data tool is shown at a viewport width of 390 CSS pixels
- **THEN** the list column is above the detail column
- **AND** the document has no horizontal overflow

## MODIFIED Requirements

### Requirement: Persistent status region

The control panel SHALL show a status region in the top bar on every tool while the page is loaded. The region SHALL show the runtime mode from `GET /api/status`, refreshed every 3000 milliseconds regardless of the active tool, as `運行中` with a green dot or `設定模式` with a yellow dot. Before the first response the region SHALL show `連線中…`. When a status request fails, the region SHALL show `無法連線` with a red dot and SHALL recover on the next successful request.

The region SHALL show `有未儲存變更` when settings have unsaved edits, and otherwise `已儲存待套用` when `settings_pending_apply` from `GET /api/status` is true. Neither text SHALL be shown otherwise. Selecting either text SHALL open the Settings tool at its active section. The last known `settings_pending_apply` value SHALL be kept while status requests fail.

#### Scenario: Status visible on another tool

- **GIVEN** the Schedule tool is active
- **WHEN** `GET /api/status` returns mode `running`
- **THEN** the status region shows `運行中`

#### Scenario: Pending apply is visible outside Settings

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator switches to the Overview tool
- **THEN** the status region shows `已儲存待套用`

#### Scenario: Pending apply survives reload

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator reloads the page
- **THEN** the status region shows `已儲存待套用`

#### Scenario: Pending apply is visible in another tab

- **GIVEN** the panel is open in two tabs
- **WHEN** the operator saves settings in the first tab
- **THEN** the second tab shows `已儲存待套用` within one polling interval

#### Scenario: Unsaved edits take precedence

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator edits a field
- **THEN** the status region shows `有未儲存變更`

#### Scenario: No pending changes

- **GIVEN** there are no unsaved edits and `settings_pending_apply` is false
- **WHEN** the status region renders
- **THEN** neither `有未儲存變更` nor `已儲存待套用` is shown

#### Scenario: Open settings from the status region

- **GIVEN** the Overview tool is active and the status region shows `已儲存待套用`
- **WHEN** the operator selects that text
- **THEN** the Settings tool is the active view

#### Scenario: Service unreachable

- **WHEN** a status request fails
- **THEN** the status region shows `無法連線`
- **AND** the active tool content remains visible
