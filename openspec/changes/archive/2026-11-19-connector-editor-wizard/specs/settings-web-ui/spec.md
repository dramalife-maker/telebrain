## ADDED Requirements

### Requirement: Connector editor as a step wizard in a side drawer

The connector editor SHALL open in a drawer that slides in from the right as an element with `role="dialog"` and `aria-modal="true"`, titled `新增連接器` when adding and `編輯連接器：<name>` when editing, `min(640px, 100vw)` wide and full screen below a 720px viewport, without a slide animation under `prefers-reduced-motion: reduce`. The sync interval, default connector, type connectors and connector list SHALL stay on the page, and the editor SHALL NOT be rendered inline on the page. Opening SHALL move focus to the first field, Tab SHALL stay within the drawer, and closing SHALL return focus to the control that opened it. The drawer SHALL present five steps named `連線`, `工具`, `狀態`, `參數` and `確認`: step 1 holds name, enabled, URL, token and `讓 AI 幫我填`; step 2 holds `讀取工具清單`, create tool, create template, external id path, update tool and update template; step 3 holds the four status values in a two-by-two grid; step 4 holds the parameter rows; step 5 shows a summary of every step, where an unset update tool reads `不更新` and an empty status reads `不同步`, together with `預覽參數`, `試推一筆` and `儲存連接器`. A step bar SHALL mark the current step with `aria-current="step"`; when adding, only visited steps SHALL be selectable, and when editing an existing connector every step SHALL be selectable. A fixed footer SHALL offer `下一步` and, from step 2 onward, `上一步`. Leaving step 1 with an empty name or URL SHALL show `必填` next to that field and stay on step 1. A successful `讓 AI 幫我填` SHALL fill the fields and move to step 2. A save error SHALL move to the step holding the offending field: template or placeholder errors to step 2, parameter definition errors to step 4, name or URL errors to step 1. Closing by the close button, Escape or the backdrop while the form has unsaved changes SHALL first ask `放棄未儲存的變更？` in the shared confirmation dialog and SHALL stay open when cancelled. A successful save SHALL close the drawer and refresh the connector list.

#### Scenario: Add opens the drawer

- **WHEN** the operator selects `新增連接器`
- **THEN** a dialog titled `新增連接器` opens on step `連線` with focus in the name field
- **AND** no connector editor is shown inline on the page

#### Scenario: Step 1 requires name and URL

- **GIVEN** the name field is empty
- **WHEN** the operator selects `下一步` on step `連線`
- **THEN** `必填` is shown next to the name field and the drawer stays on step `連線`

#### Scenario: Editing allows jumping to any step

- **WHEN** the operator opens an existing connector and selects `狀態` in the step bar
- **THEN** the drawer shows step `狀態` with the four status fields

#### Scenario: AI fill moves to the tools step

- **WHEN** `讓 AI 幫我填` succeeds on step `連線`
- **THEN** the drawer shows step `工具` with the create tool field filled

#### Scenario: Template error returns to the tools step

- **WHEN** saving on step `確認` returns HTTP 400 naming an unknown placeholder
- **THEN** the drawer shows step `工具` with the error next to the template

#### Scenario: Unsaved changes ask before closing

- **GIVEN** the operator has typed a URL and not saved
- **WHEN** the operator presses Escape
- **THEN** the confirmation `放棄未儲存的變更？` is shown and cancelling keeps the drawer open

#### Scenario: Summary shows defaults

- **GIVEN** no update tool and an empty `已取消` status
- **WHEN** the operator reaches step `確認`
- **THEN** the summary shows `不更新` for the update tool and `不同步` for `已取消`
