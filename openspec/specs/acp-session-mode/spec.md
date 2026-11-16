# acp-session-mode Specification

## Purpose

TBD - created by archiving change 'session-mode-auto-bypass'. Update Purpose after archive.

## Requirements

### Requirement: SessionMode is Auto or Bypass only

The system SHALL expose a session mode enumeration with exactly two variants: `Auto` and `Bypass`. The enumeration SHALL NOT include `Ask` or `Plan`. `Auto` SHALL mean the agent auto-allows routine tools and edits, and high-risk actions remain eligible for permission prompts. `Bypass` SHALL mean permission prompts are skipped, matching each profile's full skip-permission CLI behavior.

#### Scenario: SessionMode has only Auto and Bypass

- **WHEN** a caller selects an ACP session mode
- **THEN** the only valid variants are `Auto` and `Bypass`

##### Example: enum variants

| Variant | Meaning |
| ------- | ------- |
| `Auto` | routine auto-allow; high-risk remains eligible for prompts |
| `Bypass` | no permission prompts; full CLI skip-permission |


<!-- @trace
source: session-mode-auto-bypass
updated: 2026-09-08
code:
  - src/brain.rs
  - src/agents/acp.rs
  - examples/acp_smoke.rs
  - src/scheduler.rs
  - src/agents/profiles/kiro.rs
  - tests/acp_init_timeout.rs
  - src/agents/base.rs
  - src/agents/profile.rs
  - src/followup.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/codex.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/claude_code.rs
-->

---
### Requirement: Call sites open sessions with fixed SessionMode defaults

When opening an ACP session, the system SHALL set `OpenSessionOptions.mode` as follows: resident brain open and rebuild paths SHALL use `Auto`; scheduler agent runs SHALL use `Bypass`; followup due-agent runs SHALL use `Bypass`; inbox classifier short-lived sessions SHALL use `Auto`; schedule draft short-lived sessions SHALL use `Auto`. Inbox classifier and schedule draft sessions SHALL deny every permission request, SHALL attach no MCP servers, and SHALL use as working directory a new empty temporary directory that is removed when the session ends, including on error, timeout and cancellation. The system SHALL NOT expose settings UI, config fields, or chat commands in this change to override those defaults.

#### Scenario: Brain opens with Auto

- **WHEN** the resident brain opens or rebuilds a daily conversation ACP session
- **THEN** `OpenSessionOptions.mode` is `Auto`

#### Scenario: Unattended task paths open with Bypass

- **WHEN** a scheduler agent run or a due followup agent run is opened
- **THEN** `OpenSessionOptions.mode` is `Bypass`

#### Scenario: Text-only sessions are restricted

- **WHEN** an inbox classifier or schedule draft session is opened
- **THEN** `OpenSessionOptions.mode` is `Auto`, `mcp_servers` is empty and `cwd` is an empty temporary directory
- **AND** after the session ends that directory no longer exists

##### Example: call-site defaults

| Call site | SessionMode | Working directory |
| --------- | ----------- | ----------------- |
| Brain daily session | `Auto` | unchanged |
| Scheduler agent | `Bypass` | unchanged |
| Followup due agent | `Bypass` | unchanged |
| Inbox classifier | `Auto` | new empty temporary directory |
| Schedule draft | `Auto` | new empty temporary directory |
