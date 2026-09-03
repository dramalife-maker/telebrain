# acp-process-supervision Specification

## Purpose

TBD - created by archiving change 'acp-timeout-process-cleanup'. Update Purpose after archive.

## Requirements

### Requirement: Agent session initialization has a bounded timeout

When opening a new ACP agent session, the system SHALL wait at most 60 seconds for the agent's initialization handshake (protocol initialize, authentication, session start, mode/model/effort application) to complete. If the handshake has not completed within 60 seconds, the system SHALL abandon the attempt, treat it as a timeout failure, and terminate the underlying agent process (and any process it spawned) before returning control to the caller.

#### Scenario: Initialization handshake never responds

- **WHEN** an ACP agent process is spawned and never completes its initialization handshake
- **THEN** the system SHALL return a timeout failure no later than 60 seconds after the spawn attempt began
- **AND** the underlying agent process SHALL be terminated as part of returning that failure

#### Scenario: Initialization handshake completes within the timeout

- **WHEN** an ACP agent process completes its initialization handshake in under 60 seconds
- **THEN** the system SHALL proceed to use the resulting session normally without any timeout-related interruption


<!-- @trace
source: acp-timeout-process-cleanup
updated: 2026-09-03
code:
  - src/scheduler.rs
  - Cargo.toml
  - src/agents/acp.rs
  - src/agents/base.rs
  - src/bin/acp_shim.rs
  - tests/acp_init_timeout.rs
  - tests/acp_shim_job.rs
-->

---
### Requirement: A single prompt execution has a bounded timeout

When sending a prompt to an already-initialized agent session and waiting for its completion response, the system SHALL wait at most 10 minutes. If no completion response is received within 10 minutes, the system SHALL treat the prompt execution as a timeout failure and terminate the underlying agent process (and any process it spawned).

#### Scenario: Prompt execution never responds after successful initialization

- **WHEN** an agent session has completed initialization but a subsequently sent prompt never produces a completion response
- **THEN** the system SHALL return a timeout failure no later than 10 minutes after that prompt was sent
- **AND** the underlying agent process SHALL be terminated as part of returning that failure

#### Scenario: Prompt execution completes within the timeout

- **WHEN** a sent prompt produces a completion response in under 10 minutes
- **THEN** the system SHALL return that response normally without any timeout-related interruption


<!-- @trace
source: acp-timeout-process-cleanup
updated: 2026-09-03
code:
  - src/scheduler.rs
  - Cargo.toml
  - src/agents/acp.rs
  - src/agents/base.rs
  - src/bin/acp_shim.rs
  - tests/acp_init_timeout.rs
  - tests/acp_shim_job.rs
-->

---
### Requirement: Timeout termination cleans up the entire process tree on Windows

On Windows, when an ACP agent call is abandoned due to a timeout (initialization or prompt execution), the system SHALL terminate not only the directly spawned process but every descendant process it created (including any intermediate command-interpreter process and any child processes the agent CLI itself spawns). After termination, no process belonging to that agent invocation SHALL remain running.

#### Scenario: Agent CLI is invoked through a batch-script wrapper

- **WHEN** the configured agent command resolves to a `.cmd`/`.bat` file that Windows executes via an intermediate command-interpreter process
- **AND** a timeout occurs before the invocation completes
- **THEN** both the intermediate command-interpreter process and the real agent executable it launched SHALL be terminated

#### Scenario: Agent CLI spawns its own child process

- **WHEN** the agent CLI itself creates one or more child processes after being spawned
- **AND** a timeout occurs before the invocation completes
- **THEN** the agent CLI process and all of its child processes SHALL be terminated

#### Scenario: Non-Windows platforms are unaffected

- **WHEN** the system runs on a non-Windows platform and a timeout occurs
- **THEN** the existing process-group termination behavior SHALL apply unchanged, and no Windows-specific wrapping mechanism SHALL be invoked

<!-- @trace
source: acp-timeout-process-cleanup
updated: 2026-09-03
code:
  - src/scheduler.rs
  - Cargo.toml
  - src/agents/acp.rs
  - src/agents/base.rs
  - src/bin/acp_shim.rs
  - tests/acp_init_timeout.rs
  - tests/acp_shim_job.rs
-->