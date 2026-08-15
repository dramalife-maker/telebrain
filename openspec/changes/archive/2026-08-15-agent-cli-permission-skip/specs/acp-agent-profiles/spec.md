## ADDED Requirements

### Requirement: Profile owns agent CLI skip-permission spawn args

Each agent profile SHALL declare how skip-permission CLI flags are applied when building spawn argv. Claude Code and Cursor SHALL add their flags only when `skip_agent_permissions` is true. Kiro SHALL always append `--trust-all-tools`. Codex SHALL always append `--yolo`. If the configured base args already contain the same flag tokens, the profile SHALL NOT duplicate them. Antigravity is out of scope until a profile exists.

#### Scenario: Kiro always trusts tools

- **WHEN** a Kiro profile session is spawned with any `skip_agent_permissions` value
- **THEN** the argv includes `--trust-all-tools` after the base args (for example `kiro-cli acp --trust-all-tools`)

#### Scenario: Codex always uses yolo

- **WHEN** a Codex profile session is spawned with any `skip_agent_permissions` value
- **THEN** the argv includes `--yolo`

#### Scenario: Duplicate flags are not appended twice

- **WHEN** the configured base args already include a profile's skip-permission flag token
- **THEN** spawn argv still contains that token only once

##### Example: Kiro base already trusts tools

- **GIVEN** Kiro base args are `["acp", "--trust-all-tools"]`
- **WHEN** spawn argv is built
- **THEN** `--trust-all-tools` appears exactly once in the argv
