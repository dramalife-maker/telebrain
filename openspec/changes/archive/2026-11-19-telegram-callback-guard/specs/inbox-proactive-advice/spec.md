## ADDED Requirements

### Requirement: Telegram button callbacks are authorized

Before handling any inline button callback, including Inbox candidate, Advice and ask choice callbacks, the Telegram adapter SHALL require that the user who pressed the button is in the allowed user list of the chat containing the message, using the same rule as incoming messages; otherwise it SHALL answer the callback with `你沒有權限操作這個按鈕` and SHALL NOT perform the action or resolve the ask. An Advice callback SHALL additionally require that the message's chat id and message id equal the advice's `home_chat_id` and stored notice `sent_message_id`; otherwise it SHALL answer `這個按鈕已失效` and SHALL NOT perform the action. Failure answers shown to the presser SHALL use fixed generic text, and the underlying error SHALL be written only to the log.

#### Scenario: Non-allowed group member presses a button

- **GIVEN** an Advice notice in the home group and a group member who is not in that chat's allowed user list
- **WHEN** the member presses `加入待辦`
- **THEN** the callback is answered with `你沒有權限操作這個按鈕` and no todo is added

#### Scenario: Forged advice id

- **GIVEN** an allowed user presses a button on the notice of advice 63
- **WHEN** the callback data names advice 70
- **THEN** the callback is answered with `這個按鈕已失效` and advice 70 is not added to todos

#### Scenario: Allowed user adds the advice

- **WHEN** an allowed user presses `加入待辦` on the notice of advice 63
- **THEN** the advice is added to todos as before

#### Scenario: Sink error text stays in the log

- **WHEN** adding to todos fails with a sink error containing internal details
- **THEN** the presser sees a generic failure text without those details and the details are logged