## MODIFIED Requirements

### Requirement: Adopted habits guide Advice

While the feature is on, the initial analysis and re-evaluation prompts SHALL include an owner habits block with the unexpired memories tagged `習慣` that apply to the Advice's source chat (no scope, or that chat), newest first, at most 20 and 2000 characters, sanitised, stating that they are the owner's confirmed preferences to follow unless they would break a rule of the prompt. Without applicable habits, or with the feature off, the block SHALL be absent. The memory page SHALL show the scope of a habit as `適用：全部` or `適用：<chat title>`.

#### Scenario: Scoped habit applies only to its chat

- **GIVEN** habit A with no scope and habit B scoped to chat -100
- **WHEN** a batch from chat -100 and a batch from chat -200 are analyzed
- **THEN** the prompt for -100 has A and B, and the prompt for -200 has only A

#### Scenario: Feature off adds no habits

- **GIVEN** the feature is off and habits exist
- **WHEN** a batch is analyzed
- **THEN** the prompt has no owner habits block
