# kiro-acp-worker Specification

## Purpose

TBD - created by archiving change 'add-kiro-acp-worker'. Update Purpose after archive.

## Requirements

### Requirement: Kiro CLI can be configured as an enabled worker

Operators SHALL be able to add a Kiro agent entry under `agents` with command `kiro-cli` and args including `acp`, mark it `enabled: true`, and have telebrain build an ACP backend for it using the Kiro profile. In this change the documented default keeps `brain.agent` on a non-Kiro agent.

#### Scenario: Enabled kiro agent appears in dispatchable agents

- **WHEN** config contains an enabled agent named `kiro` with command `kiro-cli` and args `[acp]`
- **THEN** telebrain startup includes `kiro` among enabled backends and the brain prompt listing of dispatchable agents includes `kiro` with its `good_at` text

##### Example: example config shape

- **GIVEN** agents include `claude-code` (brain) and `kiro` (worker)
- **WHEN** `brain.agent` is `claude-code` and `kiro.enabled` is true
- **THEN** dispatch is able to select `kiro` while the resident brain session still uses `claude-code`

#### Scenario: Disabled kiro is omitted

- **WHEN** the kiro agent entry exists but `enabled` is false
- **THEN** telebrain does not create a backend for it and dispatch rejects that agent name as unavailable


<!-- @trace
source: add-kiro-acp-worker
updated: 2026-08-04
code:
  - config.example.yaml
  - src/telebrain/config.py
  - README.md
  - src/telebrain/agents/profiles.py
tests:
  - tests/test_config.py
  - tests/test_main.py
  - tests/test_profiles.py
-->

---
### Requirement: Worker session with Kiro supports prompt and permission asks

For an enabled Kiro worker, telebrain SHALL open (or resume) an ACP session in the run's project cwd using the existing generic ACP prompt and permission-request handling (unchanged by the Kiro profile), stream text and tool events to the existing event handlers, and answer `session/request_permission` using the existing permission policy path (allow-once / reject-once semantics without selecting always-allow options).

#### Scenario: Session open does not call authenticate

- **WHEN** a Kiro worker session is opened
- **THEN** telebrain does not call `authenticate` after `initialize`, matching the Kiro profile's `auth_method_id` of `None`

#### Scenario: Permission ask uses once semantics

- **WHEN** Kiro requests permission with options that include allow-once and allow-always style choices
- **THEN** telebrain selects an allow-once equivalent when the policy allows, and a reject-once equivalent when the policy denies, and MUST NOT select an always-allow option


<!-- @trace
source: add-kiro-acp-worker
updated: 2026-08-04
code:
  - config.example.yaml
  - src/telebrain/config.py
  - README.md
  - src/telebrain/agents/profiles.py
tests:
  - tests/test_config.py
  - tests/test_main.py
  - tests/test_profiles.py
-->

---
### Requirement: Documentation states Kiro worker prerequisites and limits

`config.example.yaml` and README SHALL document how to enable the Kiro worker, that the operator must install `kiro-cli` and run `kiro-cli login` beforehand, and that brain remains on a non-Kiro agent in this change.

#### Scenario: Example config shows kiro agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `kiro` agent example (commented or live) with `command: kiro-cli` and `args` containing `acp`

<!-- @trace
source: add-kiro-acp-worker
updated: 2026-08-04
code:
  - config.example.yaml
  - src/telebrain/config.py
  - README.md
  - src/telebrain/agents/profiles.py
tests:
  - tests/test_config.py
  - tests/test_main.py
  - tests/test_profiles.py
-->