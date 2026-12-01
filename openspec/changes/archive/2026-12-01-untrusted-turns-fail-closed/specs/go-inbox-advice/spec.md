## ADDED Requirements

### Requirement: Untrusted turns need a backend that asks before every tool

A turn whose prompt contains untrusted inbox content SHALL start only on a backend that both declares permission-gate enforcement and supports asking before every tool. Any other backend SHALL be refused with the gated-agent error before a process starts, and the refusal SHALL be recorded where that operation records its failures. Inbox support reported by the setup agents API SHALL follow the same rule.

#### Scenario: Cursor brain with advice analysis

- **GIVEN** the brain agent uses a cursor provider
- **WHEN** an advice analysis turn would start
- **THEN** no process starts and the operation fails with the gated-agent error

#### Scenario: Claude Code still allowed

- **GIVEN** the brain agent uses a claude-code provider
- **WHEN** an advice discussion turn starts
- **THEN** it runs with every tool requiring permission

#### Scenario: Setup reports limited inbox support

- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `cursor` and `agy` report inbox support false
