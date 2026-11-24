# go-codex-backend Specification

## Purpose

Defines how the Go implementation runs the codex CLI as an agent through its non-interactive `codex exec --json` mode: one process per turn, JSONL events converted to agent events, sessions continued by thread id, the telebrain MCP server injected per run, and the permission trade-off that follows from running without an approval prompt. It exists because codex has no ACP entry point.

## Requirements

### Requirement: Each codex turn runs as one exec process

The codex backend SHALL implement the agent backend and session ports by starting one `codex exec --json` process for every prompt, passing the prompt text as the last command line argument, closing the process's standard input immediately, and never going through a shell. Every run SHALL pass `--skip-git-repo-check` and `--dangerously-bypass-approvals-and-sandbox`. A new session SHALL pass `-C <working directory>`; a continued session SHALL use `codex exec resume <thread id>` and SHALL NOT pass `-C`, running the process in the working directory instead. A configured model SHALL be passed as `-m <model>` and a configured effort as `-c model_reasoning_effort=<effort>`.

#### Scenario: First turn command line

- **GIVEN** a new session with working directory `D:\work`, model `gpt-5` and effort `high`
- **WHEN** the first prompt `hello` is sent
- **THEN** one process runs `codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox -C D:\work -m gpt-5 -c model_reasoning_effort=high hello`

#### Scenario: Continued turn command line

- **GIVEN** a session whose thread id is `019f35d2-aaaa`
- **WHEN** the next prompt `again` is sent
- **THEN** one process runs `codex exec resume 019f35d2-aaaa --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox again` with its working directory set to the session's directory and no `-C` argument

#### Scenario: Prompt text is not interpreted

- **WHEN** a prompt containing double quotes, a newline, a percent sign and a backslash is sent
- **THEN** the process receives that exact text as a single argument


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: Codex events become agent events

The codex backend SHALL read the JSONL output line by line and SHALL convert it as follows: a completed `agent_message` item becomes one text event carrying the whole message, with a blank line placed before every message after the first in a turn; a `reasoning` item becomes a thought event; the first sight of a `command_execution`, `file_change`, `mcp_tool_call` or `web_search` item becomes a tool event whose title describes the item; `turn.completed` ends the turn with stop reason `end_turn`. Other event types and unknown item types SHALL be ignored without failing the turn.

#### Scenario: Message and tool sequence

- **GIVEN** output with `thread.started`, an `agent_message` "checking", an `mcp_tool_call` item started and completed, an `agent_message` "done", and `turn.completed`
- **WHEN** the turn is read
- **THEN** the events are text "checking", a tool event, text "\n\ndone", and the turn ends with stop reason `end_turn`

#### Scenario: Unknown events are ignored

- **GIVEN** output containing a `turn.started` line and an item of type `future_item`
- **WHEN** the turn is read
- **THEN** no event is produced for them and the turn still completes normally


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: Codex failures are reported to the caller

A `turn.failed` event, a non-zero exit before any `turn.completed`, and an exit without `turn.completed` SHALL make the prompt return an error. The error SHALL carry the codex error message when one was seen, otherwise the process's standard error text with the stdin notice `Reading additional input from stdin...` removed, otherwise the text `codex stream ended without turn.completed`. A non-fatal `error` item SHALL NOT fail the turn. A turn cancelled by the caller SHALL NOT be reported as an interrupted stream.

#### Scenario: turn.failed

- **GIVEN** output ending with a `turn.failed` event whose message is `quota exceeded`
- **WHEN** the turn is read
- **THEN** the prompt returns an error containing `quota exceeded`

#### Scenario: Stream ends without completion

- **GIVEN** a process that exits with status 0 after printing only `thread.started`
- **WHEN** the turn is read
- **THEN** the prompt returns an error whose text is `codex stream ended without turn.completed`

#### Scenario: Non-fatal item error

- **GIVEN** output with an `error` item followed by an `agent_message` and `turn.completed`
- **WHEN** the turn is read
- **THEN** the turn completes and the message is delivered


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: The codex thread id becomes the session id with the first turn

The session id of a codex session SHALL be empty after `Open` and SHALL become the `thread_id` of the first `thread.started` event once the first turn runs. Prompts after that SHALL continue the same thread. The brain SHALL write the session record again after any turn that changed the session id, and SHALL treat a stored empty session id as having nothing to resume, opening a new session instead. The session record command SHALL accept an empty session id.

#### Scenario: Second prompt continues the thread

- **GIVEN** a new session whose first turn printed `thread.started` with thread id `T1`
- **WHEN** a second prompt is sent
- **THEN** the second process is started with `exec resume T1` and the session id reads `T1`

#### Scenario: Brain stores the id after the first turn

- **GIVEN** the brain opens a codex session and the first turn reports thread id `T1`
- **WHEN** the introduction turns finish
- **THEN** the stored record holds session id `T1`

#### Scenario: Empty stored id is not resumed

- **GIVEN** a stored session record for a codex agent whose session id is empty
- **WHEN** a message arrives
- **THEN** the backend is asked to open a new session and is not asked to resume


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: The telebrain MCP server is injected per run

When the session options include MCP servers, every codex process SHALL receive, for each server, `-c mcp_servers.<name>.url=<url>` and `-c mcp_servers.<name>.bearer_token_env_var=<variable name>`, and the bearer token SHALL be placed only in that environment variable of the child process. The token SHALL NOT appear in the command line or in logs.

#### Scenario: Server arguments and environment

- **GIVEN** an MCP server `telebrain` at `http://127.0.0.1:8765/mcp` with token `secret`
- **WHEN** a turn is started
- **THEN** the command line has `-c mcp_servers.telebrain.url="http://127.0.0.1:8765/mcp"` and `-c mcp_servers.telebrain.bearer_token_env_var="TELEBRAIN_MCP_TOKEN"`, the child's environment has `TELEBRAIN_MCP_TOKEN=secret`, and the string `secret` is not among the arguments

#### Scenario: No servers configured

- **WHEN** a turn is started with no MCP servers
- **THEN** no `mcp_servers` argument is passed


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: Codex runs without permission gating

The codex backend SHALL run every turn with approvals and sandbox bypassed, SHALL NOT consult the session's permission gate, and SHALL treat the requested session mode as bypass regardless of the mode asked for. This limitation, that a codex agent cannot be restricted tool by tool, SHALL be stated in the project documentation of agents.

#### Scenario: Gate is never consulted

- **GIVEN** a session opened with a permission gate that denies everything
- **WHEN** a turn that calls tools runs
- **THEN** the gate is never called and the bypass flag is present on every command line


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: Cancelling a codex turn ends the process tree and keeps the thread

Cancelling a turn SHALL terminate the codex process and all of its child processes, SHALL end the pending prompt with a cancellation result rather than an interrupted-stream error, and SHALL keep the stored thread id so that the next prompt continues the thread.

#### Scenario: Cancel mid turn

- **GIVEN** a fake codex that printed `thread.started` and then blocks while holding a child process
- **WHEN** the prompt context is cancelled
- **THEN** the codex process and its child are no longer running, the prompt returns the context's cancellation error, and the session id is still the thread id


<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: Codex is a registered agent profile

The registry SHALL contain a `codex` entry that builds the codex backend, and an enabled agent with profile `codex` SHALL resolve to it with its model and effort. When the agent config leaves the command empty, the command SHALL be `codex` with no extra arguments.

#### Scenario: Resolving a codex agent

- **GIVEN** an enabled agent with profile `codex`, empty command and model `gpt-5`
- **WHEN** the resolver is asked for it
- **THEN** it returns the codex backend with model `gpt-5` and the command `codex`

<!-- @trace
source: go-codex-headless
updated: 2026-11-24
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/harness/harness_test.go
-->