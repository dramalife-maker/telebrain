## MODIFIED Requirements

### Requirement: Startup hello includes salutation only when set

The startup hello SHALL name the brain the home conversation actually runs with, decided by the same rule as `GET /api/brain`: the agent pinned by the home conversation's session record, otherwise `brain.agent`, and the model that rule gives. It SHALL read `👋 <salutation>，我回來了。大腦：<provider>（agent：<agent>，模型：<model>）`, where `<provider>` is the name of the AI Provider that agent references. When `brain.operator_salutation` is null or blank after trim, the opening SHALL be `👋 我回來了。` with no salutation. When there is no model, `，模型：<model>` SHALL be omitted. When the agent is not in the settings or its provider cannot be found, the brain part SHALL read `大腦：<agent>`, followed by `（模型：<model>）` only when there is a model.

#### Scenario: Hello without salutation

- **WHEN** telebrain sends startup hello and `operator_salutation` is null
- **THEN** the hello text starts with `👋 我回來了。`
- **AND** the hello still names the current brain agent

#### Scenario: Hello with salutation

- **WHEN** `operator_salutation` is `阿明`
- **AND** telebrain sends startup hello
- **THEN** the hello text includes `阿明` as the operator address
- **AND** the hello still names the current brain agent

#### Scenario: Hello names the provider of the session agent

- **GIVEN** `operator_salutation` `Power`, `brain.agent` `cursor`, a home session record pinned to agent `claude-code`, and agent `claude-code` referencing provider `Codex` with model `gpt-5`
- **WHEN** telebrain sends startup hello
- **THEN** the text is `👋 Power，我回來了。大腦：Codex（agent：claude-code，模型：gpt-5）`

#### Scenario: Hello without model

- **GIVEN** no salutation, no session record, and `brain.agent` `claude-code` referencing provider `Claude Code` with no model
- **WHEN** telebrain sends startup hello
- **THEN** the text is `👋 我回來了。大腦：Claude Code（agent：claude-code）`
