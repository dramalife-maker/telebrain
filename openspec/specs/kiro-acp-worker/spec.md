# kiro-acp-worker Specification

## Purpose

TBD - created by archiving change 'add-kiro-acp-worker'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/profiles/kiro.rs`（Kiro profile：不呼叫
authenticate、mode id、resume）、`src/agents/acp.rs`（`resolve_command` 的 Windows
`.cmd`/`.exe` 解析）。文件說明見根目錄 `README.md`「加 Kiro CLI 當 worker／大腦」一節。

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

`config.example.yaml` and README SHALL document how to enable the Kiro worker, that the operator must install `kiro-cli` and run `kiro-cli login` beforehand. Documentation that mentions brain composition SHALL allow Kiro as `brain.agent` and SHALL NOT claim that brain must remain on a non-Kiro agent.

#### Scenario: Example config shows kiro agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `kiro` agent example (commented or live) with `command` naming the Kiro CLI and `args` containing `acp`

<!-- @trace
source: enable-kiro-brain
updated: 2026-08-05
code:
  - AGENTS.md
  - config.example.yaml
  - src/telebrain/agents/acp.py
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - README.md
  - src/telebrain/db/schema.sql
  - scripts/spike_kiro_brain.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_brain.py
-->