# console-icon-buttons Specification

## Purpose

Console buttons use a shared icon set: icon-only for repeated, self-evident actions, icon with text for primary or consequential actions, and color to mark destructive and affirmative actions.

## Requirements

### Requirement: Shared icon set

The console SHALL draw every button icon from one inline SVG icon set through one shared helper. Icons SHALL be 16px line icons using the current text color. Text glyphs used as icons (＋, ←, →, ▸, ▶, ↑, ↓) SHALL be replaced by icons from the set.

#### Scenario: No glyph icons remain

- **WHEN** the console is loaded
- **THEN** no button label contains ＋, ←, →, ▸, ▶, ↑ or ↓ as an icon


<!-- @trace
source: console-icon-buttons
updated: 2026-12-04
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/css/shell.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/thread.js
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/schedule/rule-editor.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/models.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/icons.js
  - views/js/shell/page-state.js
-->

---
### Requirement: Icon-only buttons keep their name

An icon-only button SHALL have an accessible name equal to the text the button had before this change, and SHALL show that name as a tooltip on hover and on keyboard focus. Requirements in other specs that name a button by its text SHALL keep applying to the icon-only button with that accessible name.

#### Scenario: Tooltip on focus

- **WHEN** the operator moves keyboard focus to the edit button of an agent's 名稱 row
- **THEN** a tooltip reading `修改` is shown and the button's accessible name is `修改名稱` or `修改`

#### Scenario: Existing button reference still holds

- **GIVEN** a spec scenario chooses the `刪除` button of a skill row
- **WHEN** the skill row shows only a trash icon
- **THEN** the trash icon button has the accessible name `刪除` and performs the same action


<!-- @trace
source: console-icon-buttons
updated: 2026-12-04
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/css/shell.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/thread.js
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/schedule/rule-editor.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/models.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/icons.js
  - views/js/shell/page-state.js
-->

---
### Requirement: Button categories

Buttons SHALL follow three categories. Icon-only: back, close, add, per-row edit, delete, rename, field confirm and cancel, move up and down, previous and next month, refresh, recheck, retry, copy, expand and collapse, and immediate sync. Icon with text: 新增環境變數, save, save and apply, apply, discard, create schedule, add todo, send, download, restart and update, and every delete that removes a whole project, skill or schedule from its detail view. The agent detail header shows its enable or disable toggle and its delete as icon-only buttons next to the agent name. Text only: top-level and side navigation items other than the top bar, tabs, segmented and radio choices, setup wizard step actions, and buttons whose label is a sentence.

#### Scenario: Row actions become icons

- **WHEN** the Agent page shows a skill row
- **THEN** its edit and delete actions are icon-only buttons

#### Scenario: Save bar keeps text

- **WHEN** the settings save bar is shown
- **THEN** `放棄`, `儲存` and `儲存並套用` each show an icon and their text


<!-- @trace
source: console-icon-buttons
updated: 2026-12-04
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/css/shell.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/thread.js
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/schedule/rule-editor.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/models.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/icons.js
  - views/js/shell/page-state.js
-->

---
### Requirement: Action colors

Delete, cancel, discard and disable buttons SHALL use the danger color at rest. Enable buttons SHALL use the success color at rest. Confirm buttons SHALL use the accent color at rest. Other buttons, including the close button of drawers and dialogs, SHALL use the neutral text color. An enable or disable toggle SHALL take the color of the action it performs. Turning on project write access (開啟可寫) raises risk and SHALL use the existing warning style instead of the success color.

##### Example: toggle color

| Agent state | Button shown | Color |
| ----------- | ------------ | ----- |
| enabled | 停用 | danger |
| disabled | 啟用 | success |

#### Scenario: Delete is red before hover

- **WHEN** the Agent page is shown without pointer hover
- **THEN** the skill row delete icon uses the danger color


<!-- @trace
source: console-icon-buttons
updated: 2026-12-04
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/css/shell.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/thread.js
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/schedule/rule-editor.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/models.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/icons.js
  - views/js/shell/page-state.js
-->

---
### Requirement: Top bar shows icon and text

Each top bar navigation item (總覽, 行事曆, 收件匣, 自動化, 情境, 設定) SHALL show an icon before its text.

#### Scenario: Top bar icons

- **WHEN** the console is loaded
- **THEN** each of the six top bar items shows an icon and its text

<!-- @trace
source: console-icon-buttons
updated: 2026-12-04
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/css/shell.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/thread.js
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/schedule/rule-editor.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/models.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/icons.js
  - views/js/shell/page-state.js
-->