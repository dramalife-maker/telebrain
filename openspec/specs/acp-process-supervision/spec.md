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

When sending a prompt to an already-initialized agent session and waiting for its completion response, the system SHALL treat the wait as an idle timeout: the system SHALL abandon the prompt as a timeout failure only when no observable ACP activity has occurred for at least 10 minutes while that prompt is still unfinished. Observable ACP activity SHALL include every received ACP session notification for that session (whether or not it is translated into an application-level agent event) and every permission request received for that session. Wall-clock duration alone SHALL NOT cause a timeout while such activity continues to arrive within each 10-minute idle window. When the idle timeout fires, the system SHALL treat the prompt execution as a timeout failure and terminate the underlying agent process (and any process it spawned). The user-visible timeout error text for this failure SHALL describe lack of activity (not merely lack of a completion response).

#### Scenario: Prompt stays idle with no completion and no activity

- **WHEN** an agent session has completed initialization
- **AND** a subsequently sent prompt produces neither a completion response nor any observable ACP activity for 10 minutes
- **THEN** the system SHALL return a timeout failure no later than 10 minutes after the last observable ACP activity (or after the prompt was sent if no activity ever occurred)
- **AND** the underlying agent process SHALL be terminated as part of returning that failure

#### Scenario: Prompt completion arrives before the idle window elapses

- **WHEN** a sent prompt produces a completion response before 10 minutes of idle time elapse
- **THEN** the system SHALL return that response normally without any timeout-related interruption

#### Scenario: Ongoing activity extends a long prompt past ten minutes of wall-clock time

- **WHEN** a sent prompt remains unfinished for more than 10 minutes of wall-clock time
- **AND** observable ACP activity continues to arrive such that no idle gap reaches 10 minutes
- **THEN** the system SHALL NOT treat that prompt as a timeout failure solely because wall-clock time exceeded 10 minutes
- **AND** the system SHALL keep waiting for completion under the idle-timeout rule

#### Scenario: Timeout error text describes idle inactivity

- **WHEN** a prompt execution fails because the idle timeout fired
- **THEN** the timeout error text presented to callers SHALL indicate that the idle activity limit was exceeded


<!-- @trace
source: acp-idle-timeout-session-recover
updated: 2026-10-02
code:
  - src/agents/acp.rs
  - src/agents/base.rs
  - src/brain.rs
  - src/followup.rs
  - src/scheduler.rs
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

---
### Requirement: ACP agents start without Git Bash shell variables on Windows

On Windows, the process wrapper that launches every ACP agent CLI SHALL remove `MSYSTEM`, `EXEPATH` and `SHELL` from the environment of the agent process it starts, and SHALL pass every other environment variable unchanged. On non-Windows platforms the agent environment SHALL be unchanged.

#### Scenario: Started from a Git Bash derived shell

- **GIVEN** telebrain runs with `MSYSTEM=MINGW64`, `EXEPATH=C:\Program Files\Git\bin` and `SHELL=C:\Program Files\Git\bin\bash.exe` in its environment
- **WHEN** an ACP agent is started
- **THEN** the agent process environment contains none of `MSYSTEM`, `EXEPATH` and `SHELL`

#### Scenario: Other variables are kept

- **GIVEN** telebrain runs with `TELEBRAIN_LOG_DIR` set
- **WHEN** an ACP agent is started
- **THEN** the agent process environment contains `TELEBRAIN_LOG_DIR` with the same value

<!-- @trace
source: acp-shim-clean-shell-env
updated: 2026-11-14
code:
  - tests/acp_shim_env.rs
  - src/bin/acp_shim.rs
-->