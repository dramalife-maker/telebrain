## ADDED Requirements

### Requirement: Batch launchers refuse unsafe arguments

When the resolved agent executable is a `.cmd` or `.bat` file, the launcher SHALL refuse to start the process if any argument contains a character outside the safe set (letters, digits, and `. _ : / \ - = [ ] , *`), and SHALL return an error instead. The refusal SHALL apply to every agent launch path, including normal turns, isolated turns and handshakes.

#### Scenario: Model name with a shell metacharacter

- **GIVEN** the resolved codex executable is `codex.cmd`
- **WHEN** a turn is started with model `x&echo>injected`
- **THEN** no process is started, no command runs, and the turn fails with an error

#### Scenario: Ordinary arguments still launch

- **GIVEN** the resolved executable is a `.cmd` file
- **WHEN** a turn is started with model `gpt-5.5` and effort `high`
- **THEN** the process starts with those arguments

### Requirement: Agent model and effort values are validated on input

An agent model or effort value SHALL contain only letters, digits and `. _ : / - [ ]`, with at most 128 characters. Saving an agent through the settings API, and the MCP tools `schedule_add`, `schedule_edit` and `followup_add`, SHALL reject any other value with an error and store nothing.

#### Scenario: Brain schedules with an injected model

- **WHEN** the brain calls `schedule_add` with `agent_model` `x&calc`
- **THEN** the tool returns an error and no schedule is stored

### Requirement: Codex runs in the project directory without a path argument

The codex backend SHALL set the project directory as the process working directory and SHALL NOT pass the project path as a command-line argument.

#### Scenario: Project with a special character in its folder name

- **GIVEN** a project whose folder name contains `&`
- **WHEN** a codex turn runs for that project
- **THEN** the project path does not appear in the process arguments and the turn runs in that folder
