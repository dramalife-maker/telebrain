## MODIFIED Requirements

### Requirement: Saving settings preserves unchanged agents

Saving the settings SHALL update agents in place by id: it SHALL insert agents without an id, update agents whose fields changed, and delete only the agents whose id is absent from the saved settings. Saving settings SHALL NOT delete and recreate an agent that is present both before and after the save, and SHALL NOT clear an agent's home when the saved settings do not carry it. When an agent's name changes, the same transaction SHALL update every reference to the old name: session agents, schedule and followup agent types, advice discussion sessions and the configured brain agent.

#### Scenario: Saving the same agents keeps every session agent

- **GIVEN** agents `claude-code` and `cursor`, and sessions that reference both
- **WHEN** the settings are saved with the same two agents
- **THEN** every session still references its agent and no session summary is lost

#### Scenario: Removing an agent from the settings

- **GIVEN** agents `claude-code` and `cursor`, and a session that references `cursor`
- **WHEN** the settings are saved without `cursor`
- **THEN** the `cursor` row is gone and the session's `agent` is NULL

#### Scenario: Editing an agent keeps its sessions

- **GIVEN** an agent `claude-code` with model `haiku` and a session that references it
- **WHEN** the settings are saved with model `sonnet` for `claude-code`
- **THEN** the agent's model is `sonnet` and the session still references `claude-code`

#### Scenario: Renaming keeps identity and references

- **GIVEN** agent id 7 named `test`, the brain agent `test` and a schedule with agent type `test`
- **WHEN** the settings are saved with id 7 named `測試助手`
- **THEN** id 7 keeps its home and accessible projects, the brain agent is `測試助手` and the schedule's agent type is `測試助手`
