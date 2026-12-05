## MODIFIED Requirements

### Requirement: Adopt a proposed draft

When the thread has a pending proposal, the advice detail SHALL show above the reply draft a block listing only the fields the proposal changes (summary, facts, next step, questions, reply draft), each with the current and the proposed value; the proposed draft SHALL highlight in green the text inserted or replaced relative to the current draft. The block SHALL have the controls `採用提議` and `保留原本`. When the advice content changed after the proposal was made, the block SHALL note `建議已有新進展，這份提議是在更新前提出的`. When the two drafts together exceed 4000 characters the block SHALL show the proposed draft without highlights and note `內容較長，未標示改動處`. `採用提議` SHALL call adopt, show the adopted fields and remove the block; `保留原本` SHALL call discard and remove the block. A failure SHALL show the error in the block.

#### Scenario: Adopt

- **GIVEN** the draft `舊版可以在 [請填入日期] 前先給你` and the proposal `舊版可以在 11/13 前先給你`
- **WHEN** the advice is selected
- **THEN** `11/13` is highlighted in the proposal block
- **AND** selecting `採用提議` makes the reply draft `舊版可以在 11/13 前先給你`

#### Scenario: Stale proposal is marked

- **GIVEN** advice 20 has a pending proposal and re-evaluation then updated its summary
- **WHEN** the operator opens advice 20
- **THEN** the proposal block notes `建議已有新進展，這份提議是在更新前提出的`


