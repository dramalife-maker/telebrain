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

When opening an ACP session, the system SHALL set `OpenSessionOptions.mode` as follows: resident brain open and rebuild paths SHALL use `Auto`; scheduler agent runs SHALL use `Bypass`; followup due-agent runs SHALL use `Bypass`; inbox classifier short-lived sessions SHALL use `Bypass`. The system SHALL NOT expose settings UI, config fields, or chat commands in this change to override those defaults.

#### Scenario: Brain opens with Auto

- **WHEN** the resident brain opens or rebuilds a daily conversation ACP session
- **THEN** `OpenSessionOptions.mode` is `Auto`

#### Scenario: Unattended paths open with Bypass

- **WHEN** a scheduler agent run, a due followup agent run, or an inbox classifier session is opened
- **THEN** `OpenSessionOptions.mode` is `Bypass`

##### Example: call-site defaults

| Call site | SessionMode |
| --------- | ----------- |
| Brain daily session | `Auto` |
| Scheduler agent | `Bypass` |
| Followup due agent | `Bypass` |
| Inbox classifier | `Bypass` |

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