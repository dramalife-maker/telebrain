## MODIFIED Requirements

### Requirement: Discussion note explains how to propose a draft

The external reference note given to the brain for an advice discussion message SHALL state that when the operator asks to change or update the reply draft, or answers a pending question, or when the discussion confirms new facts, changes the next step, resolves a question or raises a new one, the brain SHALL call `inbox_advice_propose` for that advice id with the new draft in `reply_draft`, the answers in `answers`, or the complete latest `summary`, `facts`, `next_step` and `questions`, recording answered points in `facts`, SHALL NOT claim the draft was updated unless the call succeeded, and after success SHALL tell the operator that the new draft is proposed and can be adopted in the console with `採用提議`. The note SHALL also tell the brain not to invent, in a draft, information that neither the source messages nor the discussion give (a date, time, number, price, name or link) and to write it as a placeholder that starts with `[請填入`, has no `]` inside, giving `[請填入日期]` as the example, only where the operator is the one who has to supply it; a draft that asks the other side for it SHALL hold the question only, without a placeholder.

#### Scenario: Note names the propose tool

- **WHEN** the operator replies to the home notification of advice 184
- **THEN** the external reference note for that turn names `inbox_advice_propose` with advice id 184 and the rule not to claim a draft update without a successful call

#### Scenario: Update draft request leaves a proposal

- **GIVEN** advice 184 is sent with reply draft `A`
- **WHEN** the operator asks in its discussion to update the draft and the brain follows the note by calling `inbox_advice_propose` with draft `B`
- **THEN** `GET /api/inbox/advice/184/thread` returns a proposal with reply draft `B` and the reply draft stays `A` until adopted

#### Scenario: Note asks for placeholders

- **WHEN** the operator replies to the home notification of advice 184
- **THEN** the external reference note asks for `[請填入日期]`-style placeholders instead of invented information in a draft
- **AND** it says that a question to the other side is written without a placeholder
