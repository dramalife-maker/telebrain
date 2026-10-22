# heartbeat-checklist-tools Specification

## Purpose

Heartbeat checklist tools let the main conversation's brain, which has only MCP tools, list, add, and remove items in `HEARTBEAT.md` through chat without any general file access.

## Requirements

### Requirement: heartbeat_list returns numbered checklist items

The `heartbeat_list` MCP tool SHALL read `HEARTBEAT.md` in the brain working directory and return every checklist item numbered from 1. A checklist item SHALL be a line that starts with `- ` and has non-blank text after it. Headings, comments, blank lines, and empty list items SHALL NOT be counted or numbered. When there are no items, or the file does not exist, the tool SHALL return an explicit text saying the list is empty.

#### Scenario: Items are numbered in file order

- **GIVEN** `HEARTBEAT.md` contains a heading, `- watch deploys`, a blank line, and `- check new PRs`
- **WHEN** `heartbeat_list` is called
- **THEN** the result lists `1. watch deploys` and `2. check new PRs`

#### Scenario: Missing file reports an empty list

- **GIVEN** `HEARTBEAT.md` does not exist
- **WHEN** `heartbeat_list` is called
- **THEN** the result states that the list is empty and no file is created


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: heartbeat_add appends one checklist item

The `heartbeat_add` MCP tool SHALL append `- <text>` to the end of `HEARTBEAT.md`. The text SHALL be trimmed and any line breaks SHALL be collapsed to single spaces. An empty text SHALL be rejected with an error. When an existing item has exactly the same text, the tool SHALL NOT add a duplicate and SHALL report that the item already exists. When the file does not exist, the tool SHALL create it containing the heading `# Heartbeat` followed by the item. All other lines of an existing file SHALL be preserved unchanged. Writes SHALL replace the file atomically.

#### Scenario: Add to an existing file

- **GIVEN** `HEARTBEAT.md` contains `# Heartbeat` and `- watch deploys`
- **WHEN** `heartbeat_add` is called with `check new PRs`
- **THEN** the file ends with `- check new PRs` and the earlier lines are unchanged

#### Scenario: Create the file when absent

- **GIVEN** `HEARTBEAT.md` does not exist
- **WHEN** `heartbeat_add` is called with `watch deploys`
- **THEN** the file contains `# Heartbeat` and `- watch deploys`

#### Scenario: Duplicate is not added

- **GIVEN** `HEARTBEAT.md` already contains `- watch deploys`
- **WHEN** `heartbeat_add` is called with `watch deploys`
- **THEN** the file is unchanged and the result says the item already exists

##### Example: input normalisation

| text argument | outcome |
|---------------|---------|
| `  check mail  ` | appends `- check mail` |
| `line one\nline two` | appends `- line one line two` |
| `   ` | error, file unchanged |


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: heartbeat_remove deletes one checklist item

The `heartbeat_remove` MCP tool SHALL delete exactly one checklist item identified either by its 1-based number as shown by `heartbeat_list` or by text exactly equal to an item. It SHALL report the removed item. When no item matches, it SHALL return an error and leave the file unchanged. All non-item lines SHALL be preserved.

#### Scenario: Remove by number

- **GIVEN** the list is `1. watch deploys` and `2. check new PRs`
- **WHEN** `heartbeat_remove` is called with `1`
- **THEN** `watch deploys` is removed and `check new PRs` remains

#### Scenario: Remove by exact text

- **GIVEN** the list contains `check new PRs`
- **WHEN** `heartbeat_remove` is called with `check new PRs`
- **THEN** that item is removed

#### Scenario: Unknown item is an error

- **GIVEN** the list has two items
- **WHEN** `heartbeat_remove` is called with `5`
- **THEN** the result is an error and the file is unchanged


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Heartbeat tools are registered and permitted

The three tools SHALL be listed in the MCP tool names and SHALL be included in the permission-title allowlist used by the brain's permission gate. When the heartbeat file path has not been configured on the tools, each tool SHALL return an error text and SHALL NOT touch the file system.

#### Scenario: Tools appear in the allowlist

- **WHEN** the permission titles for `heartbeat_add` are computed
- **THEN** they include the `mcp__<server>__heartbeat_add` title

#### Scenario: Unconfigured path returns an error

- **GIVEN** the tools were built without a heartbeat file path
- **WHEN** `heartbeat_list` is called
- **THEN** the result is an error text and no file access occurred


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Default briefing explains when to use heartbeat tools

The built-in default brain briefing SHALL tell the agent to record things that have no fixed time and need ongoing attention or periodic self-checks with `heartbeat_add`, even when the user does not mention the heartbeat; to use `schedule_add` for things with a fixed time; to use `heartbeat_remove` when the user wants to stop tracking something; and to report the changed item after any change. The briefing SHALL NOT use a keyword list to decide this. A briefing stored in settings SHALL continue to be used unchanged.

#### Scenario: Default briefing contains the guidance

- **WHEN** the briefing is assembled from the built-in default template
- **THEN** the text mentions `heartbeat_add`, `heartbeat_remove`, and `schedule_add` together with the fixed-time versus ongoing-attention distinction

#### Scenario: Stored briefing is unchanged

- **GIVEN** a custom briefing is stored in settings
- **WHEN** the briefing is assembled
- **THEN** the result is built from the stored text and does not include the default guidance

<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->