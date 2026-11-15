## MODIFIED Requirements

### Requirement: List-detail layout

The control panel SHALL provide a list-detail layout with a list column and a detail column. The Context, Settings, Schedule and Inbox tools SHALL present their list in the list column and their selected item or section in the detail column. At viewport widths of 800 CSS pixels or more the columns SHALL sit side by side and SHALL scroll independently. From 641 to 799 CSS pixels the list column SHALL stack above the detail column and both SHALL scroll together. At 640 CSS pixels or less the tool SHALL show only one column at a time: opening the tool without a selection in the URL SHALL show the list; selecting an item SHALL show only the detail with a back control at its top labelled `← <list name>`, and SHALL add a browser history entry; the back control and the browser Back SHALL return to the list at its previous scroll position with focus on the item that was opened. Opening a URL with a selection at 640 CSS pixels or less SHALL show that detail with the back control. The hidden column SHALL be removed from the accessibility tree and from keyboard focus. Resizing across 640 CSS pixels SHALL keep the current selection.

#### Scenario: Wide window scrolls columns independently

- **GIVEN** the viewport width is 1440 CSS pixels
- **AND** the Settings tool shows a section taller than the viewport
- **WHEN** the operator scrolls the detail column
- **THEN** the list column stays at the same position

#### Scenario: Medium window stacks

- **WHEN** the Context tool is shown at a viewport width of 700 CSS pixels
- **THEN** the list column is above the detail column
- **AND** the document has no horizontal overflow

#### Scenario: Phone drills into an item

- **GIVEN** the Schedule tool at a viewport width of 390 CSS pixels showing the list
- **WHEN** the operator selects a schedule
- **THEN** only its detail is shown with `← 排程` at the top

#### Scenario: Back returns to the list

- **GIVEN** the operator scrolled the schedule list and opened a schedule at 390 CSS pixels
- **WHEN** the operator selects `← 排程` or uses the browser Back
- **THEN** the list is shown at its previous scroll position
- **AND** focus is on the schedule that was opened

##### Example: back labels

| Tool | Back label |
| ---- | ---------- |
| Settings | `← 設定` |
| Schedule | `← 排程` |
| Context | `← 情境` |
| Inbox | `← 收件匣` |

