## ADDED Requirements

### Requirement: Todo added from an advice carries the advice's summary

When a todo is created by adding an advice to todos (the console, the Mini App or the `advice:add:<id>` notification button), its title SHALL be the advice's AI title, and its content SHALL be, in order and separated by blank lines: `摘要` followed by the summary, `下一步` followed by the next step, `待釐清` followed by the clarification questions as a `- ` list, then a `---` line, `原始訊息` and the existing `[inbox]` multi-line content of the source message including its `id:` line. A section whose value is empty SHALL be omitted, and known facts SHALL NOT be included. When the advice has no readable AI result, the title and content SHALL fall back to the existing `[inbox]` format; when only the AI title is blank, the title SHALL fall back to the first line of the `[inbox]` content while the content keeps the new layout. Adding a message from the inbox digest confirmation SHALL keep the existing format.

#### Scenario: Advice todo uses the AI title and summary

- **GIVEN** advice A-267 titled `查玩家標籤 0 的原因並回覆 Danny` with a summary, a next step and two clarification questions
- **WHEN** the owner adds it to todos
- **THEN** the new todo's title is `查玩家標籤 0 的原因並回覆 Danny`
- **AND** its content starts with `摘要`, then `下一步`, then `待釐清` with two `- ` lines, then `---`, `原始訊息` and the `[inbox]` block with its `id:` line

#### Scenario: Empty sections are omitted

- **GIVEN** an advice with a summary and a next step but no clarification questions
- **WHEN** it is added to todos
- **THEN** the content has no `待釐清` section

#### Scenario: Digest confirmation keeps the old format

- **WHEN** the owner adds a message from the inbox digest confirmation
- **THEN** the todo content is the `[inbox]` multi-line format as before