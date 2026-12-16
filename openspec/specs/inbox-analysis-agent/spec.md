# inbox-analysis-agent Specification

## Purpose

Choose the agent that runs the background inbox analysis (digest classification, advice analysis and re-evaluation, habit learning), separately from the agent the owner talks with.

## Requirements

### Requirement: Inbox background turns use the analysis agent

The setting `inbox.analysis_agent` SHALL name the agent of the background inbox turns: the digest classifier, the proactive advice analysis and re-evaluation, and the daily habit analysis. When the setting is blank after trimming whitespace, those turns SHALL use `brain.agent`. A discussion of advice with the user SHALL keep using `brain.agent`. A blank setting SHALL store no row.

#### Scenario: Blank follows the brain agent

- **GIVEN** `brain.agent` is `claude-code`
- **WHEN** `inbox.analysis_agent` is blank, only spaces, or ` cheap `
- **THEN** the analysis agent is `claude-code`, `claude-code` and `cheap`


<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->

---
### Requirement: The analysis agent is checked when saved

Saving settings SHALL refuse an `inbox.analysis_agent` that names no agent of `agents`, or names a disabled agent, with a field error on `inbox.analysis_agent`. Startup SHALL NOT be blocked by such a value; a background turn that cannot resolve the agent SHALL fail as any other analysis failure. When an agent is renamed in the same save, a setting that still names its old name SHALL follow the new name.

#### Scenario: A missing or disabled agent is refused

- **GIVEN** an enabled agent `claude-code` and a disabled agent `off`
- **WHEN** settings are saved with `inbox.analysis_agent` blank, `claude-code`, `missing` and `off`
- **THEN** the first two save, and the last two return a field error on `inbox.analysis_agent`

#### Scenario: A renamed agent is followed

- **GIVEN** stored agent 7 is named `test` and `inbox.analysis_agent` is `test`
- **WHEN** settings are saved renaming agent 7 to `測試助手`
- **THEN** `inbox.analysis_agent` becomes `測試助手`, and a blank setting stays blank


<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->

---
### Requirement: The analysis agent applies without a restart

A save request that omits `inbox.analysis_agent` SHALL keep the stored value. A save that changes only `inbox.show_tab` and `inbox.analysis_agent` SHALL NOT mark settings as pending apply, and the console SHALL treat the field as live.

#### Scenario: The setting applies without a restart

- **GIVEN** the stored analysis agent is `claude-code`
- **WHEN** settings are saved without the field, then with the field blank
- **THEN** the first save keeps `claude-code`, the second stores blank, and the second adds no pending apply


<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->

---
### Requirement: The console offers only agents that can analyse the inbox

The analysis agent dropdown SHALL show an agent whose provider kind is reported with `inbox_supported` false by `GET /settings/api/setup/agents` as disabled, with the note `不能分析收件匣`. The stored value SHALL stay shown and selected even when it is such an agent. When the support of a kind is unknown, because the request failed or the kind is not listed, its agents SHALL stay selectable.

#### Scenario: An agent that cannot analyse is not selectable

- **GIVEN** a `claude-code` agent that is supported and an `agy` agent that is not
- **WHEN** the owner opens the analysis agent dropdown
- **THEN** the `agy` agent is disabled with the note 不能分析收件匣, and the `claude-code` agent and 跟助理相同 are selectable

#### Scenario: A stored unsupported agent stays shown

- **GIVEN** the stored analysis agent is an `agy` agent
- **WHEN** the settings page loads
- **THEN** the dropdown shows that agent as selected with the note, and the form has no unsaved change

#### Scenario: Unknown support does not block

- **GIVEN** `GET /settings/api/setup/agents` fails
- **WHEN** the owner opens the analysis agent dropdown
- **THEN** every agent is selectable

<!-- @trace
source: inbox-analysis-agent
updated: 2026-12-16
code:
  - scripts/test-views.cjs
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - services/inbox/digest_test.go
-->