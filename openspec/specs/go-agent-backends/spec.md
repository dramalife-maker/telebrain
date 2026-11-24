# go-agent-backends Specification

## Purpose

Defines how the Go implementation selects and runs agent CLIs that speak ACP: a registry that maps a configured profile name to a backend, the per-agent behavior of the claude-code, cursor and agy profiles, the default launch commands, and how agent processes are terminated. It exists so a new agent is added by adding one file and one registry entry, without branching on the agent name anywhere else.

## Requirements

### Requirement: Agent backends are resolved through a registry

The Go implementation SHALL resolve the backend of a configured agent by looking up its profile name in a registry that lists every supported profile explicitly, and SHALL NOT register profiles through package initialization side effects. The resolver SHALL use only the registry entry to build the backend, SHALL fall back to the profile's default command and arguments when the agent config leaves them empty, and SHALL fail with a message naming the profile when it has no registry entry.

#### Scenario: Supported profiles resolve to a backend

- **GIVEN** enabled agents with profiles `claude-code`, `cursor` and `agy`
- **WHEN** the resolver is asked for each agent by name
- **THEN** each call returns a backend and the model and effort of that agent's config

#### Scenario: Unregistered profile is reported

- **GIVEN** an enabled agent whose profile is `kiro`
- **WHEN** the resolver is asked for that agent
- **THEN** it returns an error that names the profile and says it is not supported yet

#### Scenario: Empty command and arguments use the profile defaults

- **GIVEN** an enabled `cursor` agent with an empty command and no arguments
- **WHEN** the resolver builds its backend
- **THEN** the backend runs `agent` with the argument `acp`

---
### Requirement: Profile defaults have a single source

The default command and default arguments of each profile SHALL be defined once, in the settings domain, and used both when settings are saved and when the resolver builds a backend. The defaults SHALL be: `claude-code` runs `claude-agent-acp` with `--allowedTools mcp__*`; `cursor` runs `agent` with `acp`; `agy` runs `agy` with `acp`; `codex` runs `codex` with no arguments; `kiro` runs `kiro-cli` with `acp`.

#### Scenario: Saved defaults match the resolver

- **GIVEN** an `agy` agent saved with an empty command and no arguments
- **WHEN** the settings are read back and the resolver builds the backend
- **THEN** the stored command is `agy`, the stored arguments are `["acp"]`, and the backend runs the same command line

---
### Requirement: ACP profiles supply the agent specific session behavior

The ACP backend SHALL call its profile for every step that differs between agents and SHALL NOT branch on the profile name. A profile SHALL provide the spawn arguments for a session mode, an optional authenticate step after initialization, how a session mode is applied, how a stored session is resumed, and how model and effort are applied. Each profile SHALL be testable against a fake RPC without starting a process.

#### Scenario: Claude Code profile keeps its current behavior

- **WHEN** a session is opened and resumed through the claude-code profile
- **THEN** no authenticate request is sent, the mode is set with `session/set_mode` using `acceptEdits` for auto and `bypassPermissions` for bypass, resume uses `session/resume`, and model and effort are set as config options when given

#### Scenario: Cursor profile authenticates and loads sessions

- **WHEN** a session is opened and later resumed through the cursor profile
- **THEN** an `authenticate` request with method id `cursor_login` is sent after initialization, the mode id is `agent` for both auto and bypass, and resume uses `session/load`

#### Scenario: Cursor bypass adds the force flag

- **GIVEN** base arguments `["acp"]`
- **WHEN** the cursor profile builds spawn arguments for bypass mode and for auto mode
- **THEN** bypass yields `["--force", "acp"]`, auto yields `["acp"]`, and a base that already contains `--force` is not given a second one

#### Scenario: Agy profile uses its own flags and mode

- **GIVEN** base arguments `["acp"]`
- **WHEN** the agy profile builds spawn arguments
- **THEN** bypass yields `["acp", "--dangerously-skip-permissions"]` and auto yields `["acp"]`; the mode id is `agent`, resume uses `session/load`, and model and effort are set as config options when given

#### Scenario: Handshake does not know the profile

- **WHEN** the ACP backend handshake runs with a fake profile that records its calls
- **THEN** the recorded calls are authenticate, then open or resume, then apply mode, then apply model and effort, in that order, with no reference to a profile name

---
### Requirement: Agent processes are started and terminated as a tree

On Windows the backend SHALL start an agent process in a new process group without opening a console window, and SHALL end it by terminating the whole process tree, so that child processes of the agent do not outlive it. On other platforms the backend SHALL start the agent in its own process group and terminate the group. The forced end after the close grace period, and the kill used when a handshake fails, SHALL both use this termination.

#### Scenario: Killing a session ends its child processes

- **GIVEN** a fake agent that starts a long-running child process and reports the child's process id
- **WHEN** the session is killed
- **THEN** the agent process and the child process are no longer running

#### Scenario: Close escalates to terminating the tree

- **GIVEN** a fake agent that ignores the closed input stream and starts a child process
- **WHEN** the session is closed and the grace period passes
- **THEN** the agent and its child are terminated and `Close` returns

---
### Requirement: Unregistered profiles are a configuration error, not a crash

Selecting an agent whose profile has no registry entry SHALL produce an error value returned to the caller, and SHALL NOT panic or start a process.

#### Scenario: Resolving an unsupported agent starts nothing

- **GIVEN** an enabled agent with profile `codex` and no codex entry registered
- **WHEN** the resolver is asked for that agent
- **THEN** it returns an error that names the profile, and no process has been started
