## MODIFIED Requirements

### Requirement: Add to todos from the Telegram Advice notification

When Advice delivers a home notification it SHALL attach one inline button `加入待辦` whose callback data is `advice:add:<advice_id>`. Pressing it SHALL run the same add-to-todo procedure as `POST /api/inbox/advice/{id}/accept`, using the inbound source message with the highest message id owned by that advice, the configured todo destination and content template, and persisting the returned ref as the advice `todo_ref`. On success the callback answer SHALL be `已加入待辦 <ref>` and the first row of the keyboard SHALL be replaced by a single status button `已加入待辦 <ref>` with callback data `advice:done:<advice_id>`, where a ref made only of digits is shown as `#<ref>`. When the advice already has a `todo_ref`, pressing either button SHALL answer `已加入待辦 <ref>` and show the status button without adding again. While the same source message is being added the answer SHALL say it is in progress and the keyboard SHALL stay unchanged. When the todo sink fails the answer SHALL contain the error, `todo_ref` SHALL stay null, and the keyboard SHALL stay unchanged. When the advice is dismissed, resolved, unknown, or owns no inbound source, the answer SHALL state that and the keyboard SHALL be removed.

Below that button the notification SHALL carry a second row of two inline buttons, `已處理` with callback data `advice:handled:<advice_id>` and `不需要` with callback data `advice:not_needed:<advice_id>`, while the advice is neither dismissed nor resolved, whether or not it has a `todo_ref`. Pressing one SHALL dismiss the advice with the reason `handled` or `not_needed` by the same procedure as `POST /api/inbox/advice/{id}/dismiss` with that reason; on success the callback answer SHALL be `已標為已處理` or `已標為不需要` and the keyboard SHALL be removed. When the advice is already dismissed, resolved or unknown, the answer SHALL state that, no decision SHALL be recorded, and the keyboard SHALL be removed. While its source message is being added the answer SHALL say it is in progress, no decision SHALL be recorded and the keyboard SHALL stay unchanged. These callbacks SHALL be authorized like every other Advice callback.

Whenever Advice edits a home notification it SHALL attach the keyboard matching the advice's current state: `加入待辦` when the advice is neither dismissed nor resolved and has no `todo_ref`, the status button when it has a `todo_ref`, the row `已處理`, `不需要` when it is neither dismissed nor resolved, and no buttons when it is dismissed or resolved. When the owner restores a dismissed advice whose notification was delivered, the notification SHALL get back the keyboard matching its state. Platforms without inline buttons SHALL send and edit the notification text unchanged.

#### Scenario: Add from Telegram

- **GIVEN** advice 70 was delivered with a `加入待辦` button and owns inbound source messages 16728 and 16741
- **WHEN** the operator presses `加入待辦` and the todo sink returns ref `42`
- **THEN** the todo is created from message 16741 and advice 70 has `todo_ref` `42`
- **AND** the callback answer is `已加入待辦 #42` and the first row of the keyboard shows only `已加入待辦 #42`
- **AND** the second row still shows `已處理` and `不需要`

#### Scenario: Already added in the console

- **GIVEN** advice 70 already has `todo_ref` `42` and its Telegram notification still shows `加入待辦`
- **WHEN** the operator presses `加入待辦`
- **THEN** no todo is created and the first row of the keyboard becomes `已加入待辦 #42`

#### Scenario: Sink failure keeps the button

- **WHEN** the operator presses `加入待辦` for advice 70 and the todo sink fails with `notion 無回應`
- **THEN** the callback answer contains `notion 無回應`, advice 70 keeps a null `todo_ref`, and the `加入待辦` button remains

#### Scenario: Mark as handled from Telegram

- **GIVEN** advice 70 is open and its notification shows `已處理` and `不需要`
- **WHEN** the operator presses `已處理`
- **THEN** advice 70 is dismissed and its `dismiss` decision has detail `{"reason":"handled"}`
- **AND** the callback answer is `已標為已處理` and the notification carries no buttons

#### Scenario: Already dismissed in the console

- **GIVEN** advice 70 was dismissed in the console and its Telegram notification still shows its buttons
- **WHEN** the operator presses `不需要`
- **THEN** no decision is recorded, the answer states the advice is already dismissed, and the keyboard is removed

#### Scenario: Dismiss while the source is being added

- **GIVEN** the source message of advice 70 is being added to the todos
- **WHEN** the operator presses `不需要`
- **THEN** advice 70 stays open with no `dismiss` decision, the answer says the add is in progress, and the keyboard is unchanged

#### Scenario: Add on a dismissed advice

- **GIVEN** advice 70 was dismissed in the console and its Telegram notification still shows `加入待辦`
- **WHEN** the operator presses `加入待辦`
- **THEN** no todo is created, the answer states the advice is already dismissed, and the keyboard is removed

#### Scenario: Restore puts the buttons back

- **GIVEN** advice 70 was delivered and then marked `不需要` from Telegram, which removed its buttons
- **WHEN** the owner restores advice 70
- **THEN** its notification carries `加入待辦` and the row `已處理`, `不需要` again

#### Scenario: Updated notification keeps the button

- **GIVEN** advice 70 has no `todo_ref`
- **WHEN** re-evaluation updates advice 70 and its home notification is edited
- **THEN** the edited notification still carries the `加入待辦` button and the row `已處理`, `不需要`

#### Scenario: Updated notification of a dismissed advice

- **GIVEN** advice 70 is dismissed
- **WHEN** its home notification is edited
- **THEN** the edited notification carries no buttons

#### Scenario: Resolved notification drops the button

- **WHEN** re-evaluation resolves advice 70 and its home notification is edited
- **THEN** the edited notification carries no buttons
