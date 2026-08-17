# cursor-acp-worker Specification

## Purpose

TBD - created by archiving change 'add-cursor-acp-worker'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/profiles/cursor.rs`（Cursor profile：
authenticate、mode id、resume）、`src/agents/acp.rs`（backend 套用 profile、Windows
`.cmd` 解析）。文件說明見根目錄 `README.md`「加 Cursor CLI 當 worker」一節。

## Requirements

### Requirement: Cursor CLI can be configured as an enabled worker

Operators SHALL be able to add a Cursor agent entry under `agents` with `profile: cursor` and `enabled: true`, and have telebrain build an ACP backend for it using the Cursor profile. When `command` or `args` are omitted, spawn SHALL use the Cursor profile defaults (`agent` and `["acp"]`). Explicit `command` and `args` SHALL still be accepted as overrides.

#### Scenario: Enabled cursor agent appears in dispatchable agents

- **WHEN** config contains an enabled agent named `cursor` with `profile: cursor`
- **THEN** telebrain startup includes `cursor` among enabled backends and the brain prompt listing of dispatchable agents includes `cursor` with its `good_at` text

##### Example: example config shape

- **GIVEN** agents include `claude-code` (brain) and `cursor` (worker with `profile: cursor`)
- **WHEN** `brain.agent` is `claude-code` and `cursor.enabled` is true
- **THEN** dispatch is able to select `cursor` while the resident brain session still uses `claude-code`

#### Scenario: Disabled cursor is omitted

- **WHEN** the cursor agent entry exists but `enabled` is false
- **THEN** telebrain does not create a backend for it and dispatch rejects that agent name as unavailable


<!-- @trace
source: bind-agent-cli-to-profile
updated: 2026-08-17
code:
  - src/scheduler.rs
  - src/config.rs
  - src/main.rs
  - src/settings/page.html
  - README.md
  - src/mcp/tools.rs
  - src/brain.rs
  - src/settings/tests.rs
  - config.example.yaml
-->

---
### Requirement: Worker session with Cursor supports prompt and permission asks

For an enabled Cursor worker, telebrain SHALL open (or resume) an ACP session in the run's project cwd, stream text and tool events to the existing event handlers, and answer `session/request_permission` using the existing permission policy path (allow-once / reject-once semantics without selecting always-allow options).

#### Scenario: Permission ask uses once semantics

- **WHEN** Cursor requests permission with options that include allow-once and allow-always style choices
- **THEN** telebrain selects an allow-once equivalent when the policy allows, and a reject-once equivalent when the policy denies, and MUST NOT select an always-allow option


<!-- @trace
source: add-cursor-acp-worker
updated: 2026-08-03
code:
  - src/telebrain/agents/profiles.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - README.md
  - src/telebrain/agents/acp.py
  - src/telebrain/config.py
tests:
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_profiles.py
  - tests/test_main.py
-->

---
### Requirement: Documentation states Cursor worker prerequisites and limits

`config.example.yaml` and README SHALL document how to enable the Cursor worker, that the operator must install and log in to Cursor CLI beforehand, that choosing the `cursor` profile supplies the default command and `acp` args, and that Cursor blocking extensions are auto-declined. Documentation that mentions brain composition SHALL allow Cursor as `brain.agent` and SHALL NOT claim that brain must remain on a non-Cursor agent.

#### Scenario: Example config shows cursor agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `cursor` agent example (commented or live) with `profile: cursor`
- **AND** if that example includes `command` or `args`, they match the Cursor profile defaults

<!-- @trace
source: bind-agent-cli-to-profile
updated: 2026-08-17
code:
  - src/scheduler.rs
  - src/config.rs
  - src/main.rs
  - src/settings/page.html
  - README.md
  - src/mcp/tools.rs
  - src/brain.rs
  - src/settings/tests.rs
  - config.example.yaml
-->