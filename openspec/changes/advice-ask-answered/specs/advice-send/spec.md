## MODIFIED Requirements

### Requirement: Confirmation before sending

In the console and the Mini App, the reply draft card SHALL show `送出` and each clarification question that has no recorded answer SHALL show `代問` while the feature is on; a question marked answered SHALL NOT show `代問`. Pressing either SHALL open a confirmation (a dialog on desktop, a bottom sheet on the phone) stating that the message is sent from the owner's account to the named chat (with its chat id) and topic as a reply to the quoted counterpart message, with the text prefilled (the current draft, or the question) and editable; only `確認送出` SHALL call the send API. `送出` SHALL be disabled with a hint while the draft contains `[請填入`, and confirming SHALL be disabled while the edited text contains it. On success the confirmation SHALL close with `已送出` and the discussion SHALL refresh; on failure the error SHALL show in the confirmation with the text kept.

#### Scenario: Owner edits and sends a question

- **GIVEN** the feature is on and question 1 reads `需要報價的數量大約多少？`
- **WHEN** the owner presses `代問`, edits the text, and presses `確認送出`
- **THEN** the send API is called once with the edited text and `origin_kind = question`
- **AND** the confirmation closes and the discussion lists the message as `你代發`

#### Scenario: Draft with placeholder cannot be sent

- **GIVEN** the reply draft contains `[請填入單價]`
- **WHEN** the Advice detail is shown
- **THEN** `送出` is disabled and the hint names one unfilled placeholder

#### Scenario: Answered question has no ask button

- **GIVEN** the feature is on and question 1 of Advice 184 is marked `已回答` while question 2 is not
- **WHEN** the Advice detail is shown on the desktop or the phone
- **THEN** question 1 shows no `代問` and question 2 shows `代問`
