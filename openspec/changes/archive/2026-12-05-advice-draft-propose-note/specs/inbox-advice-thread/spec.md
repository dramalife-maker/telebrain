## ADDED Requirements

### Requirement: Discussion note explains how to propose a draft

The external reference note given to the brain for an advice discussion message SHALL state that when the operator asks to change or update the reply draft, or answers a pending question, the brain SHALL call `inbox_advice_propose` for that advice id with the new draft in `reply_draft` or the answers in `answers`, SHALL NOT claim the draft was updated unless the call succeeded, and after success SHALL tell the operator that the new draft is proposed and can be adopted in the console with `採用新草稿`.

#### Scenario: Note names the propose tool

- **WHEN** the operator replies to the home notification of advice 184
- **THEN** the external reference note for that turn names `inbox_advice_propose` with advice id 184 and the rule not to claim a draft update without a successful call

#### Scenario: Update draft request leaves a proposal

- **GIVEN** advice 184 is sent with reply draft `A`
- **WHEN** the operator asks in its discussion to update the draft and the brain follows the note by calling `inbox_advice_propose` with draft `B`
- **THEN** `GET /api/inbox/advice/184/thread` returns a proposal with reply draft `B` and the reply draft stays `A` until adopted

