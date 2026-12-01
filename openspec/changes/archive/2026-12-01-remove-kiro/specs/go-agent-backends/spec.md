## ADDED Requirements

### Requirement: Kiro is not a supported profile

The supported agent profiles SHALL be `claude-code`, `cursor`, `agy` and `codex`. A provider, agent or setting that names profile `kiro` SHALL be rejected with the existing unknown-variant error, and the setup wizard, AI Provider section and model catalog SHALL NOT list Kiro.

#### Scenario: Saving a Kiro provider

- **WHEN** the settings API receives a provider with kind `kiro`
- **THEN** it returns the unknown-variant error listing `claude-code`, `cursor`, `agy`, `codex`, and stores nothing

#### Scenario: Wizard and AI Provider section

- **WHEN** the operator opens the setup wizard or the AI Provider section
- **THEN** no Kiro option or tab is shown

## MODIFIED Requirements

### Requirement: Agent backends are resolved through a registry

The Go implementation SHALL resolve the backend of a configured agent by looking up its profile name in a registry that lists every supported profile explicitly, and SHALL NOT register profiles through package initialization side effects. The resolver SHALL use only the registry entry to build the backend, SHALL fall back to the profile's default command and arguments when the agent config leaves them empty, and SHALL fail with a message naming the profile when it has no registry entry.

#### Scenario: Supported profiles resolve to a backend

- **GIVEN** enabled agents with profiles `claude-code`, `cursor` and `agy`
- **WHEN** the resolver is asked for each agent by name
- **THEN** each call returns a backend and the model and effort of that agent's config

#### Scenario: Unregistered profile is reported

- **GIVEN** an enabled agent whose profile has no registry entry
- **WHEN** the resolver is asked for that agent
- **THEN** it returns an error that names the profile and says it is not supported yet

#### Scenario: Empty command and arguments use the profile defaults

- **GIVEN** an enabled `cursor` agent with an empty command and no arguments
- **WHEN** the resolver builds its backend
- **THEN** the backend runs `agent` with the argument `acp`

### Requirement: Profile defaults have a single source

The default command and default arguments of each profile SHALL be defined once, in the settings domain, and used both when settings are saved and when the resolver builds a backend. The defaults SHALL be: `claude-code` runs `claude-agent-acp` with `--allowedTools mcp__*`; `cursor` runs `agent` with `acp`; `agy` runs `agy` with `acp`; `codex` runs `codex` with no arguments.

#### Scenario: Saved defaults match the resolver

- **GIVEN** an `agy` agent saved with an empty command and no arguments
- **WHEN** the settings are read back and the resolver builds the backend
- **THEN** the stored command is `agy`, the stored arguments are `["acp"]`, and the backend runs the same command line
