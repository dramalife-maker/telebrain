## MODIFIED Requirements

### Requirement: Brain proposes drafts and answers

MCP SHALL expose `inbox_advice_propose` with `advice_id`, optional `reply_draft`, optional `summary`, optional `facts` (list), optional `next_step`, optional `questions` (list) and optional `answers` of question indexes from 0 with answers, and `inbox_advice_adopt_draft` with `advice_id`. Propose SHALL require a `sent` advice, valid indexes and at least one field; `questions` and `answers` SHALL NOT be given together and the call SHALL return an error when both are. The given content fields SHALL replace the pending proposal, which SHALL record a fingerprint of the advice content it was based on, and answers SHALL merge into the answered questions. Adopt SHALL write every field carried by the pending proposal into the advice content, leave the other fields as they currently are, clear the recorded answers when the proposal carried `questions`, edit the delivered Telegram advice notice in place to the new content without a new message, and clear the proposal, or fail when there is none. Adopted content SHALL be the current advice content that later re-evaluation builds on. `POST /api/inbox/advice/{id}/proposal/adopt` SHALL behave as adopt and `/discard` SHALL clear the proposal, each returning HTTP 400 when there is no proposal.

#### Scenario: Propose then adopt

- **GIVEN** advice 20 with draft `A`
- **WHEN** the brain proposes draft `B` and the panel adopts it
- **THEN** the advice reply draft is `B` and there is no pending proposal

#### Scenario: Invalid question index

- **GIVEN** advice 20 with 3 questions
- **WHEN** the brain proposes an answer for index 3
- **THEN** the tool returns an error and nothing changes

#### Scenario: Propose several fields

- **GIVEN** advice 20 with summary `A` and next step `N1`
- **WHEN** the brain proposes summary `B` and facts `[已確認三款]` and the panel adopts it
- **THEN** the summary is `B`, the facts are `[已確認三款]`, the next step stays `N1` and there is no pending proposal

#### Scenario: Questions and answers together are refused

- **WHEN** the brain proposes `questions` and `answers` in one call for advice 20
- **THEN** the tool returns an error and nothing changes

#### Scenario: New questions clear old answers

- **GIVEN** advice 20 with question 0 answered
- **WHEN** the brain proposes `questions` `[要加入哪個 Game list？]` and the panel adopts it
- **THEN** the questions are the new list and no question is marked answered

### Requirement: Discussion note explains how to propose a draft

The external reference note given to the brain for an advice discussion message SHALL state that when the operator asks to change or update the reply draft, or answers a pending question, or when the discussion confirms new facts, changes the next step, resolves a question or raises a new one, the brain SHALL call `inbox_advice_propose` for that advice id with the new draft in `reply_draft`, the answers in `answers`, or the complete latest `summary`, `facts`, `next_step` and `questions`, recording answered points in `facts`, SHALL NOT claim the draft was updated unless the call succeeded, and after success SHALL tell the operator that the new draft is proposed and can be adopted in the console with `採用提議`.

#### Scenario: Note names the propose tool

- **WHEN** the operator replies to the home notification of advice 184
- **THEN** the external reference note for that turn names `inbox_advice_propose` with advice id 184 and the rule not to claim a draft update without a successful call

#### Scenario: Update draft request leaves a proposal

- **GIVEN** advice 184 is sent with reply draft `A`
- **WHEN** the operator asks in its discussion to update the draft and the brain follows the note by calling `inbox_advice_propose` with draft `B`
- **THEN** `GET /api/inbox/advice/184/thread` returns a proposal with reply draft `B` and the reply draft stays `A` until adopted


