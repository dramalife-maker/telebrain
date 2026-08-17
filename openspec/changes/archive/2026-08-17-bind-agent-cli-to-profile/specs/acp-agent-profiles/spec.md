## ADDED Requirements

### Requirement: Profile owns default command and base args

Each known agent profile SHALL declare a default spawn command and default base args. When an agent config omits `command` or leaves it empty, spawn SHALL use that profile's default command. When the agent config omits `args` (the key is absent), spawn SHALL use that profile's default base args. When `args` is present, including an empty list, spawn SHALL use the configured args. When `command` is present and non-empty, spawn SHALL use that command. Windows path resolution for `.cmd` / `.exe` SHALL still apply to the resolved command string.

#### Scenario: Omitted command and args use profile defaults

- **WHEN** config contains an enabled agent with `profile: kiro` and no `command` or `args` keys
- **THEN** spawn uses command `kiro-cli` and base args `["acp"]`

##### Example: profile defaults

| profile | default command | default args |
| --- | --- | --- |
| claude-code | claude-agent-acp | [] |
| cursor | agent | ["acp"] |
| kiro | kiro-cli | ["acp"] |
| codex | codex | [] |

#### Scenario: Explicit command overrides the profile default

- **WHEN** config contains an agent with `profile: kiro` and `command: kiro-cli.exe`
- **THEN** spawn uses command `kiro-cli.exe`
- **AND** omitted args still default to `["acp"]`

#### Scenario: Explicit empty args are not replaced by profile defaults

- **WHEN** config contains an agent with `profile: cursor`, `command: agent`, and `args: []`
- **THEN** spawn base args are empty before profile skip-permission flags are applied
