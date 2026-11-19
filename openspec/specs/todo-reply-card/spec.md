# todo-reply-card Specification

## Purpose

Gives every successful todo tool call a fixed-format confirmation card that the brain relays to the operator unchanged, so todo confirmations look the same each time.

## Requirements

### Requirement: Todo tools return a confirmation card

On success, `mytodo_add`, `mytodo_update`, `mytodo_start`, `mytodo_complete` and `mytodo_cancel` SHALL return a confirmation card followed by a relay instruction line. The card SHALL consist of, in order: a first line `<icon> 已<action>待辦 #<id>` with `✅ 新增`, `✏️ 更新`, `▶️ 開始`, `✔️ 完成` or `✖️ 取消` for the respective tool; a line with the todo's display title; a line joining with `｜` only the present values among `狀態：<未開始|進行中|已完成|已取消>`, `類型：<type name>`, `開始：<start>` and `期限：<due>` using the todo's existing display format for times; when the todo has values for parameters defined on its resolved connector, a line `參數：` followed by `<label> <value>` pairs joined with `、`; and when a required parameter of that connector resolves to blank, a line `⚠️ 缺少參數：<labels joined with 、>（補上後才會同步）`. Lines without content SHALL be omitted. The relay instruction line SHALL start with `【回覆指示】` and tell the brain to send the card unchanged with at most one added sentence after it. Title and parameter values SHALL be escaped so that the card renders literally when sent with format `richMessage`. Failure results SHALL keep their existing error text.

#### Scenario: Add a typed todo with a due date

- **GIVEN** type `工作` with no connector parameters
- **WHEN** the brain calls `mytodo_add` with title `報價單`, type `工作` and due `2026-11-21 18:00`, creating todo 31
- **THEN** the result starts with `✅ 已新增待辦 #31`, then `報價單`, then a line containing `狀態：未開始｜類型：工作｜期限：` followed by the due time

#### Scenario: Missing required parameter is flagged

- **GIVEN** type `工作` routes to a connector with required parameter `assignee` labeled `指派人` and no default
- **WHEN** the brain adds a `工作` todo without params
- **THEN** the card contains `⚠️ 缺少參數：指派人（補上後才會同步）`

#### Scenario: Completing a todo

- **WHEN** the brain calls `mytodo_complete` for todo 31
- **THEN** the result starts with `✔️ 已完成待辦 #31` and the status segment reads `狀態：已完成`

#### Scenario: Empty fields are omitted

- **WHEN** a todo without type, start or due is added
- **THEN** the third line is `狀態：未開始` with no other segments

#### Scenario: Title with markup characters renders literally

- **WHEN** a todo titled `*急* 報價_v2` is added and the card is resolved as rich message content
- **THEN** the rendered text shows `*急* 報價_v2` literally


<!-- @trace
source: todo-reply-card
updated: 2026-11-19
code:
  - scripts/test-control-panel.cjs
  - src/static/index.html
  - src/static/js/settings/todo-sync.js
  - src/brain.rs
  - src/mcp/tools.rs
  - src/static/css/pages.css
  - docs/design/frontend.md
-->

---
### Requirement: Brain relays the todo card unchanged

The default brain briefing SHALL instruct the brain that when a todo tool returns a card, it SHALL place the card unchanged in the `send_message` text, omitting the `【回覆指示】` line, and MAY add at most one sentence after the card.

#### Scenario: Default briefing contains the relay rule

- **WHEN** the default brain briefing is rendered
- **THEN** it contains the instruction to relay the todo card unchanged with at most one added sentence

<!-- @trace
source: todo-reply-card
updated: 2026-11-19
code:
  - scripts/test-control-panel.cjs
  - src/static/index.html
  - src/static/js/settings/todo-sync.js
  - src/brain.rs
  - src/mcp/tools.rs
  - src/static/css/pages.css
  - docs/design/frontend.md
-->