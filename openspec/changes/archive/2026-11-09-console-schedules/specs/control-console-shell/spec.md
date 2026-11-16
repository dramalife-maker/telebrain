## MODIFIED Requirements

### Requirement: Model selects use the monospace font

Every model select in the control panel SHALL use the monospace font stack, including the Brain section, the Agent rows and the schedule detail.

#### Scenario: Model selects are monospace

- **WHEN** the Brain section, an Agent row and the model field of an agent schedule detail are visible
- **THEN** each model select resolves its font family to `"JetBrains Mono", Consolas, monospace`
