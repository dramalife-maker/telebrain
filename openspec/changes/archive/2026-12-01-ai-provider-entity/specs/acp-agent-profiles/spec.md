## MODIFIED Requirements

### Requirement: Profile owns default command and base args

Each known kind SHALL declare a default spawn command and default base args. When a provider's command is empty, spawn SHALL use that kind's default command. When a provider's args are null, spawn SHALL use that kind's default base args. When a provider's args are set, including an empty list, spawn SHALL use them. When a provider's command is non-empty, spawn SHALL use that command. Windows path resolution for `.cmd` / `.exe` SHALL still apply to the resolved command string.

#### Scenario: Empty command and null args use kind defaults

- **WHEN** an agent uses a `kiro` provider with empty command and null args
- **THEN** spawn uses command `kiro-cli` and base args `["acp"]`

##### Example: kind defaults

| kind | default command | default args |
| --- | --- | --- |
| claude-code | claude-agent-acp | ["--allowedTools", "mcp__*"] |
| cursor | agent | ["acp"] |
| kiro | kiro-cli | ["acp"] |
| codex | codex | [] |
| agy | agy | ["acp"] |

#### Scenario: Explicit command overrides the kind default

- **WHEN** an agent uses a `kiro` provider with command `kiro-cli.exe` and null args
- **THEN** spawn uses command `kiro-cli.exe`
- **AND** args still default to `["acp"]`

#### Scenario: Explicit empty args are not replaced by kind defaults

- **WHEN** an agent uses a `cursor` provider with command `agent` and args `[]`
- **THEN** spawn base args are empty before profile skip-permission flags are applied
