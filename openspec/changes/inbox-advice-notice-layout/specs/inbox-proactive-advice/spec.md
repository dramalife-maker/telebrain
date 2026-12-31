## ADDED Requirements

### Requirement: Telegram Advice notification layout

The home notification of an Advice SHALL be sent and edited as Telegram HTML with every value from the analysis, the chat titles and the memo escaped. Its displayed text SHALL be, in this order: the kind label and the displayed title in bold; a line `<source> · A-<id>` with the source as chat title, ` › ` and topic title; for kind `track` the lines of the tracking; `👉 <next step>`; the summary; for kind `fyi` with a memo, `要記的內容：` followed by the memo title and content, and its tag and expiry when present; `待釐清：` followed by one `• ` line per question; `回覆草稿（點一下複製）：` followed by the draft in a preformatted block; and the footer `（直接回覆此訊息以接續討論）`. The parts SHALL be separated by blank lines, and a part whose value is empty SHALL be omitted with its label. The displayed text SHALL NOT exceed the platform message length: a longer text SHALL keep the title, the source line and the footer and have the parts between them cut and followed by ` [TRUNCATED]`, without breaking a tag or an escape. The notification of an Advice that was resolved SHALL read `已結束：你已在來源聊天處理` and the line `<source> · A-<id>`, without the content of the Advice. Notifications delivered earlier SHALL keep their text until they are edited.

#### Scenario: Action notification

- **GIVEN** Advice 20 of kind `action` from topic `活動名單` of chat `營運討論群` with title `確認活動範圍`, a next step, one question and a draft
- **WHEN** it is delivered to the operator home
- **THEN** the first line is `確認活動範圍` in bold and the second line is `營運討論群 › 活動名單 · A-20`
- **AND** the `👉` line comes before the summary, the draft is in a preformatted block, and the last line is `（直接回覆此訊息以接續討論）`

#### Scenario: Markup in the content is shown as text

- **WHEN** the title is `a <b> & c` and the draft holds `</pre>`
- **THEN** the notification is delivered and shows both texts literally

#### Scenario: Empty parts are left out

- **WHEN** a suggestion has no question and no draft
- **THEN** the notification has neither `待釐清：` nor `回覆草稿`

#### Scenario: Long content keeps title, source and footer

- **WHEN** the displayed text would be longer than the platform limit
- **THEN** the delivered text has the title, the source line, ` [TRUNCATED]` and the footer, and its displayed length is within the limit

#### Scenario: Resolved notification

- **WHEN** Advice 20 is resolved because the owner answered in the source chat
- **THEN** its notification reads `已結束：你已在來源聊天處理` and `營運討論群 › 活動名單 · A-20`

### Requirement: Telegram notification buttons follow the kind

The notification of an open Advice SHALL carry the buttons of the kind it shows. For `action`: the row `加入待辦` or its status button, and the row `已處理`, `不需要`. For `fyi`: the row `記下來` with callback data `advice:memo:<advice_id>`, present only when the suggestion has a memo, and `加入待辦` or its status button, and the row `已處理`, `不需要`. For `track`: the row `催` with callback data `track:nudge:<advice_id>` and `結案` with callback data `track:close:<advice_id>`, and the row `不需要`. When a re-evaluation changes the kind, the text and the buttons of the edited notification SHALL be of the same kind. When the owner changes the kind of an Advice in the console or the Mini App, its delivered notification SHALL be edited to the text and buttons of the new kind; a failed edit SHALL be logged and SHALL NOT undo the change.

#### Scenario: Buttons of each kind

- **WHEN** open Advice without a todo are delivered
- **THEN** their keyboards are as in the table

##### Example: keyboards

| Kind | Memo | Row 1 | Row 2 |
| ---- | ---- | ----- | ----- |
| action | any | `加入待辦` | `已處理`, `不需要` |
| fyi | present | `記下來`, `加入待辦` | `已處理`, `不需要` |
| fyi | absent | `加入待辦` | `已處理`, `不需要` |
| track | any | `催`, `結案` | `不需要` |

#### Scenario: Re-evaluation turns an action into tracking

- **GIVEN** Advice 20 of kind `action` was delivered
- **WHEN** a re-evaluation changes it to kind `track`
- **THEN** the edited notification starts with `【追蹤】` and carries `催`, `結案` and `不需要`

#### Scenario: Owner changes the kind in the console

- **GIVEN** Advice 20 of kind `action` was delivered
- **WHEN** the owner changes it to `fyi` in the console
- **THEN** its notification is edited to start with `【知會】` and carries the buttons of `fyi`

### Requirement: Save a memo from the Telegram Advice notification

Pressing `記下來` SHALL act only for `chat.admin_id` and SHALL save the memo stored in the suggestion by the same procedure as `POST /api/inbox/advice/{id}/memo` without a memory to replace. On success the callback answer SHALL be `已記下 M-<memory_id>`; when the Advice was dismissed with it, as an Advice of kind `fyi` is, the keyboard SHALL be replaced by a single button `已記下 M-<memory_id>` with callback data `advice:saved:<advice_id>`; pressing that button SHALL change nothing and answer `已記下`. When the Advice stays open the keyboard SHALL become the one matching it. A press by anyone else SHALL save nothing, keep the keyboard and answer that only the owner can do this. When the suggestion has no memo any more, nothing SHALL be saved, the answer SHALL be `這則沒有要記的內容` and the keyboard SHALL become the one matching the Advice. When the Advice is dismissed or resolved, nothing SHALL be saved, the answer SHALL state it and the keyboard SHALL be removed. When the memory rules refuse the memo or the memories are full, the answer SHALL state the reason and the keyboard SHALL stay unchanged.

#### Scenario: Owner saves the memo

- **GIVEN** open Advice 30 of kind `fyi` has a memo and its notification shows `記下來`
- **WHEN** the owner presses `記下來` and the memory gets id 12
- **THEN** memory 12 holds the memo, Advice 30 leaves the open list, and the notification carries the single button `已記下 M-12`

#### Scenario: Another allowed user presses it

- **GIVEN** user 7702 is an allowed user of the operator home and is not `chat.admin_id`
- **WHEN** user 7702 presses `記下來`
- **THEN** no memory is created and the keyboard is unchanged

#### Scenario: Memories are full

- **GIVEN** the global memories are at their limit
- **WHEN** the owner presses `記下來`
- **THEN** no memory is created, Advice 30 stays open, the answer states the limit, and the button remains

## MODIFIED Requirements

### Requirement: Telegram notification labels informational Advice

The title of the Telegram Advice notification of a suggestion with kind `fyi` SHALL start with `【知會】`, and of a suggestion with kind `track` SHALL start with `【追蹤】`; a `track` notification SHALL list before the summary the lines `等誰：<waiting_on>`, `等什麼：<waiting_for>` and, when it has a due date, `期限：<M/D>（<weekday>）`. Re-evaluation SHALL keep the kind and memo of an Advice unchanged, except where the decisions `track` and `update` with a kind described in inbox-tracking change the kind and tracking.

#### Scenario: Informational Advice is labelled in Telegram

- **WHEN** a suggestion of kind `fyi` without a next step is delivered to the operator home
- **THEN** the displayed notification text starts with `【知會】` followed by the title
- **AND** it has no `👉` line

#### Scenario: Tracking Advice is labelled in Telegram

- **WHEN** a suggestion of kind `track` waiting on `王小明` for `報價單` due 2026-12-19 is delivered to the operator home
- **THEN** the displayed notification text starts with `【追蹤】` followed by the title
- **AND** it lists before the summary `等誰：王小明`, `等什麼：報價單` and `期限：12/19（六）`

### Requirement: Advice has a short title

An initial analysis `suggest` result SHALL include `title`, a Traditional Chinese phrase naming the matter; a missing or blank title SHALL be invalid output, and a title longer than 20 characters after trimming SHALL be cut to 20 characters with a warning logged. `skip` and `duplicate` results SHALL have no title. A re-evaluation `update` and a discussion proposal MAY give a new title under the same length rule; a missing or blank title SHALL keep the stored one, and the re-evaluation prompt SHALL ask to keep the current title unless the matter has turned into another one. The displayed title of an Advice SHALL be its title, or its summary when it has none; the console list and detail heading, the Mini App list and detail heading, the first line of the Telegram Advice notification, and the default memo title SHALL use the displayed title, while the summary SHALL stay in the body. Existing rows SHALL NOT be rewritten.

#### Scenario: New Advice shows its title

- **GIVEN** the analyzer returns suggest with title `Paul 要新版 mock` and a two-sentence summary
- **WHEN** the Advice is delivered and listed
- **THEN** the Telegram notification has the first line `Paul 要新版 mock` in bold and still contains the two-sentence summary
- **AND** the console and Mini App lists show `Paul 要新版 mock`, and the detail page shows the title as heading and the summary in the body

#### Scenario: Update without a title keeps the title

- **GIVEN** Advice 20 has title `Paul 要新版 mock`
- **WHEN** a re-evaluation returns `update` with a new summary and no title
- **THEN** Advice 20 keeps the title `Paul 要新版 mock` and shows the new summary

#### Scenario: Long title is cut

- **WHEN** the analyzer returns a suggest whose title is 30 characters
- **THEN** the stored title is its first 20 characters and a warning is logged

#### Scenario: Old Advice without a title shows its summary

- **GIVEN** Advice 15 was stored before titles existed
- **WHEN** it is listed
- **THEN** the API returns its summary as `title` and the stored row is unchanged

### Requirement: Add to todos from the Telegram Advice notification

When Advice delivers a home notification of kind `action` or `fyi` it SHALL attach an inline button `加入待辦` whose callback data is `advice:add:<advice_id>`. Pressing it SHALL run the same add-to-todo procedure as `POST /api/inbox/advice/{id}/accept`, using the inbound source message with the highest message id owned by that advice, the configured todo destination and content template, and persisting the returned ref as the advice `todo_ref`. On success the callback answer SHALL be `已加入待辦 <ref>` and the button SHALL be replaced by a status button `已加入待辦 <ref>` with callback data `advice:done:<advice_id>`, where a ref made only of digits is shown as `#<ref>`. When the advice already has a `todo_ref`, pressing either button SHALL answer `已加入待辦 <ref>` and show the status button without adding again. While the same source message is being added the answer SHALL say it is in progress and the keyboard SHALL stay unchanged. When the todo sink fails the answer SHALL contain the error, `todo_ref` SHALL stay null, and the keyboard SHALL stay unchanged. When the advice is dismissed, resolved, unknown, or owns no inbound source, the answer SHALL state that and the keyboard SHALL be removed.

Below that button a notification of kind `action` or `fyi` SHALL carry a second row of two inline buttons, `已處理` with callback data `advice:handled:<advice_id>` and `不需要` with callback data `advice:not_needed:<advice_id>`, while the advice is neither dismissed nor resolved, whether or not it has a `todo_ref`. Pressing one SHALL dismiss the advice with the reason `handled` or `not_needed` by the same procedure as `POST /api/inbox/advice/{id}/dismiss` with that reason; on success the callback answer SHALL be `已標為已處理` or `已標為不需要` and the keyboard SHALL be removed. When the advice is already dismissed, resolved or unknown, the answer SHALL state that, no decision SHALL be recorded, and the keyboard SHALL be removed. While its source message is being added the answer SHALL say it is in progress, no decision SHALL be recorded and the keyboard SHALL stay unchanged. These callbacks SHALL be authorized like every other Advice callback.

Whenever Advice edits a home notification it SHALL attach the keyboard matching the advice's current state and the kind the notification shows: for kind `track` the keyboard of the requirement "Telegram notification buttons follow the kind"; otherwise `加入待辦` when the advice is neither dismissed nor resolved and has no `todo_ref`, the status button when it has a `todo_ref`, the row `已處理`, `不需要` when it is neither dismissed nor resolved, and no buttons when it is dismissed or resolved. When the owner restores a dismissed advice whose notification was delivered, the notification SHALL get back the keyboard matching its state. Platforms without inline buttons SHALL send and edit the notification text unchanged.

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
