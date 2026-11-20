# console-changelog Specification

## Purpose

Shows operators what changed in each telebrain version inside the control console, using the project's CHANGELOG as the single source and flagging an unseen update on the version indicator.

## Requirements

### Requirement: Changelog API

The settings API SHALL expose `GET /api/changelog` under the same same-origin check as the settings API. The response SHALL be built from `CHANGELOG.md` embedded at compile time and SHALL contain `current_version` equal to the running binary's version and `releases`, newest first, each with `version`, `date` (or null when absent), and `sections`, each with `title` and `items`. Release headings SHALL be parsed from lines of the form `## [<version>] - <date>`; the `Unreleased` release SHALL be omitted. Section headings SHALL be parsed from `### <name>` lines and their titles SHALL be mapped as Added to `新增`, Changed to `變更`, Fixed to `修正`, Removed to `移除`, Security to `安全` and Deprecated to `即將移除`, keeping any other name unchanged. Each item SHALL be the text of one `- ` bullet with its indented continuation lines joined by a space. Text before the first release heading SHALL be ignored. The response SHALL NOT include HTML.

#### Scenario: Releases are parsed without Unreleased

- **GIVEN** the embedded changelog has `## [Unreleased]`, `## [0.9.0] - 2026-11-19` with `### Added` and one bullet, and `## [0.8.1] - 2026-11-16` with `### Fixed` and one bullet
- **WHEN** the console requests `GET /api/changelog`
- **THEN** `releases` lists `0.9.0` before `0.8.1`, has no `Unreleased` entry, and the `0.9.0` section title is `新增`

#### Scenario: Continuation lines join the item

- **GIVEN** a bullet whose text continues on an indented next line
- **WHEN** the changelog is parsed
- **THEN** the item is one string containing both lines joined by a space


<!-- @trace
source: console-changelog
updated: 2026-11-20
code:
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/changelog.rs
  - src/lib.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - src/static/css/shell.css
  - src/static/index.html
  - src/static/js/shell/changelog.js
  - src/static/js/shell/status.js
-->

---
### Requirement: Changelog dialog from the version indicator

The console's runtime indicator showing `v<version> · 已運行 …` SHALL be a button with an accessible name that includes `更新紀錄`. Selecting it SHALL open a dialog titled `更新紀錄` that loads `GET /api/changelog` and lists every release as a collapsible group whose summary reads `v<version>` followed by ` · <date>` when a date exists; the release equal to `current_version`, or the first release when none matches, SHALL be expanded and the others collapsed. Each section SHALL show its title and its items as a list. Item text SHALL be inserted as text, with spans wrapped in backticks shown as inline code, and SHALL never be inserted as markup. A load failure SHALL show `無法載入更新紀錄` inside the dialog. The dialog SHALL close with its close control or Escape and return focus to the indicator.

#### Scenario: Open the dialog

- **WHEN** the operator selects the version indicator
- **THEN** a dialog titled `更新紀錄` opens with the current version expanded and older versions collapsed

#### Scenario: Markup in an item stays text

- **GIVEN** an item containing `<b>粗體</b>` and `` `todo_ref` ``
- **WHEN** the dialog renders it
- **THEN** the literal text `<b>粗體</b>` is shown and `todo_ref` is shown as inline code

#### Scenario: Load failure

- **WHEN** `GET /api/changelog` fails
- **THEN** the dialog shows `無法載入更新紀錄`


<!-- @trace
source: console-changelog
updated: 2026-11-20
code:
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/changelog.rs
  - src/lib.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - src/static/css/shell.css
  - src/static/index.html
  - src/static/js/shell/changelog.js
  - src/static/js/shell/status.js
-->

---
### Requirement: Unseen update indicator

The console SHALL store, in browser local storage, the last version whose changelog the operator opened. When the running version differs from the stored value, including when none is stored, the version indicator SHALL show a small dot and its accessible name SHALL mention that there is a new update. Opening the changelog dialog SHALL store the running version and remove the dot.

#### Scenario: Dot after an upgrade

- **GIVEN** local storage records `0.8.1` and the running version is `0.9.0`
- **WHEN** the console loads
- **THEN** the version indicator shows the dot

#### Scenario: Dot clears after viewing

- **GIVEN** the version indicator shows the dot
- **WHEN** the operator opens the changelog dialog
- **THEN** the dot disappears and stays hidden after reloading the page

<!-- @trace
source: console-changelog
updated: 2026-11-20
code:
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/changelog.rs
  - src/lib.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - src/static/css/shell.css
  - src/static/index.html
  - src/static/js/shell/changelog.js
  - src/static/js/shell/status.js
-->