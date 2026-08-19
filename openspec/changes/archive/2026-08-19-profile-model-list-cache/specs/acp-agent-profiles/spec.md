## ADDED Requirements

### Requirement: Profile owns model list

Each known agent profile SHALL expose a model list. Profiles that have a non-interactive vendor CLI list command SHALL spawn that command using the given command binary and parse model ids from its output. The Claude Code profile SHALL NOT spawn a CLI to list models; its list SHALL come from the seeder catalog. A parse or spawn failure SHALL return an error to the caller and SHALL NOT invent a list.

#### Scenario: Kiro lists models via CLI

- **WHEN** `list_models` runs for the kiro profile with a command that prints a JSON model list
- **THEN** the returned entries include the model ids from that output

#### Scenario: Claude Code does not spawn a list CLI

- **WHEN** `list_models` runs for the claude-code profile
- **THEN** the implementation does not require a vendor `model list` subprocess to succeed
- **AND** the returned ids include the seeder ids such as `haiku` and `opus`
