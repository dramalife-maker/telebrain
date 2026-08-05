## MODIFIED Requirements

### Requirement: Documentation states Kiro worker prerequisites and limits

`config.example.yaml` and README SHALL document how to enable the Kiro worker, that the operator must install `kiro-cli` and run `kiro-cli login` beforehand. Documentation that mentions brain composition SHALL allow Kiro as `brain.agent` and SHALL NOT claim that brain must remain on a non-Kiro agent.

#### Scenario: Example config shows kiro agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `kiro` agent example (commented or live) with `command` naming the Kiro CLI and `args` containing `acp`
