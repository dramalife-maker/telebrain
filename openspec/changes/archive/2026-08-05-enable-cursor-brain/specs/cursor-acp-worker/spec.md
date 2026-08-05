## MODIFIED Requirements

### Requirement: Documentation states Cursor worker prerequisites and limits

`config.example.yaml` and README SHALL document how to enable the Cursor worker, that the operator must install and log in to Cursor CLI beforehand, and that Cursor blocking extensions are auto-declined. Documentation that mentions brain composition SHALL allow Cursor as `brain.agent` and SHALL NOT claim that brain must remain on a non-Cursor agent.

#### Scenario: Example config shows cursor agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `cursor` agent example (commented or live) with `command: agent` and `args` containing `acp`
