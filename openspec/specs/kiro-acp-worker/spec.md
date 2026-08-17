# kiro-acp-worker Specification

## Purpose

TBD - created by archiving change 'add-kiro-acp-worker'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/profiles/kiro.rs`（Kiro profile：不呼叫
authenticate、mode id、resume）、`src/agents/acp.rs`（`resolve_command` 的 Windows
`.cmd`/`.exe` 解析）。文件說明見根目錄 `README.md`「加 Kiro CLI 當 worker／大腦」一節。

## Requirements

### Requirement: Kiro CLI can be configured as an enabled worker

Operators SHALL be able to add a Kiro agent entry under `agents` with `profile: kiro` and `enabled: true`, and have telebrain build an ACP backend for it using the Kiro profile. When `command` or `args` are omitted, spawn SHALL use the Kiro profile defaults (`kiro-cli` and `["acp"]`). Explicit `command` and `args` SHALL still be accepted as overrides.

#### Scenario: Enabled kiro agent appears in dispatchable agents

- **WHEN** config contains an enabled agent named `kiro` with `profile: kiro`
- **THEN** telebrain startup includes `kiro` among enabled backends and the brain prompt listing of dispatchable agents includes `kiro` with its `good_at` text

##### Example: example config shape

- **GIVEN** agents include `claude-code` (brain) and `kiro` (worker with `profile: kiro`)
- **WHEN** `brain.agent` is `claude-code` and `kiro.enabled` is true
- **THEN** dispatch is able to select `kiro` while the resident brain session still uses `claude-code`

#### Scenario: Disabled kiro is omitted

- **WHEN** the kiro agent entry exists but `enabled` is false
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

`config.example.yaml` and README SHALL document how to enable the Kiro worker, that the operator must install `kiro-cli` and run `kiro-cli login` beforehand, and that choosing the `kiro` profile supplies the default command and `acp` args. Documentation that mentions brain composition SHALL allow Kiro as `brain.agent` and SHALL NOT claim that brain must remain on a non-Kiro agent.

#### Scenario: Example config shows kiro agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `kiro` agent example (commented or live) with `profile: kiro`
- **AND** if that example includes `command` or `args`, they match the Kiro profile defaults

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