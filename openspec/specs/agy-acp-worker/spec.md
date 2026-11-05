# agy-acp-worker Specification

## Purpose

Enable Antigravity (`agy`) CLI to be configured and dispatched as an ACP worker agent in telebrain.

## Requirements

### Requirement: Antigravity CLI can be configured as an enabled worker

Operators SHALL be able to configure an agent entry under `agents` with `profile: agy` and `enabled: true`, and have telebrain build an ACP backend for it using the Antigravity profile. When `command` or `args` are omitted, spawn SHALL use the Antigravity profile defaults (`agy-acp` and `[]`). Explicit `command` and `args` SHALL still be accepted as overrides.

#### Scenario: Enabled agy agent appears in dispatchable agents
- **WHEN** config contains an enabled agent with `profile: agy`
- **THEN** telebrain startup includes the agent among enabled backends and the dispatchable agents listing includes it with its `good_at` description

#### Scenario: Disabled agy agent is omitted from dispatch
- **WHEN** an agent entry with `profile: agy` exists but has `enabled: false`
- **THEN** telebrain does not create an active backend for it and dispatch rejects that agent name as unavailable


<!-- @trace
source: add-agy-acp-worker
updated: 2026-11-05
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/agy.rs
  - src/db/settings.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/config.rs
  - README.md
  - src/agents/resolve.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Worker session with Antigravity supports prompt, mode, and permission asks

For an enabled Antigravity worker, telebrain SHALL open (or resume) an ACP session in the target project cwd, stream text and tool events, and answer `session/request_permission` using telebrain permission policies.
In `Bypass` mode, the profile SHALL inject `--dangerously-skip-permissions` into spawn arguments.

#### Scenario: Bypass mode injects skip permissions flag
- **WHEN** telebrain spawns an Antigravity worker session in Bypass mode
- **THEN** spawn arguments include `--dangerously-skip-permissions`

#### Scenario: Auto mode does not inject dangerously-skip-permissions
- **WHEN** telebrain spawns an Antigravity worker session in Auto mode
- **THEN** spawn arguments do not include `--dangerously-skip-permissions`


<!-- @trace
source: add-agy-acp-worker
updated: 2026-11-05
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/agy.rs
  - src/db/settings.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/config.rs
  - README.md
  - src/agents/resolve.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Antigravity profile lists available models from CLI

The Antigravity profile SHALL query available models by executing `agy models` and parsing the tab-separated model id and label output.

#### Scenario: Parse agy models output
- **WHEN** `agy models` outputs lines with tab-separated model ID and display label
- **THEN** the profile parses each line into a `ModelEntry` with matching `id` and `label`

##### Example: parsing models
| CLI Output Line | Parsed Model ID | Parsed Model Label |
| --- | --- | --- |
| `gemini-3.8-flash-high\tGemini 3.8 Flash (High)` | `gemini-3.8-flash-high` | `Gemini 3.8 Flash (High)` |
| `claude-sonnet-4-6\tClaude Sonnet 4.6 (Thinking)` | `claude-sonnet-4-6` | `Claude Sonnet 4.6 (Thinking)` |

<!-- @trace
source: add-agy-acp-worker
updated: 2026-11-05
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/agy.rs
  - src/db/settings.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/config.rs
  - README.md
  - src/agents/resolve.rs
  - src/agents/profiles/mod.rs
-->