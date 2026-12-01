## ADDED Requirements

### Requirement: AI Provider tab edits launch settings

Each AI Provider tab SHALL let the operator edit the provider's command, args and environment variables, showing that empty command and args mean the defaults and listing environment variables by name with masked values. Saving SHALL go through the existing save and apply flow. The Agent editor's AI Provider field SHALL choose one provider by display name. The setup wizard SHALL save the brain agent referencing the default provider of the chosen kind.

#### Scenario: Add a config folder variable

- **WHEN** the operator adds `CLAUDE_CONFIG_DIR=D:\claude-work` on the Claude Code tab and saves and applies
- **THEN** the provider stores the variable and the tab shows it by name with a masked value

#### Scenario: Agent picks a provider

- **GIVEN** providers `Claude Code` and `Claude Code (2)`
- **WHEN** the operator edits an agent
- **THEN** the AI Provider field lists both by name and saving stores the chosen provider id
