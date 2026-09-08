## MODIFIED Requirements

### Requirement: Inbox confirmation callbacks are independent of ask timeouts

Inbox confirmation inline actions SHALL be handled by a dedicated callback path that does not use the timed `ChatAdapter::ask` oneshot map. Choosing add SHALL invoke the local personal-todo write with the multiline `[inbox]` template and mark the triple `captured`. Choosing dismiss SHALL mark `dismissed` without creating a todo. Duplicate callbacks for an already marked triple SHALL be idempotent. These actions SHALL NOT call Notion `create_task`.

The system SHALL answer an inbox confirmation callback query only after the corresponding action has finished, and the answer text SHALL report the outcome: added together with the local todo id, dismissed, already processed, record not found, or failed together with the reason. A failure outcome SHALL be presented as an alert; every other outcome SHALL be presented as a toast. Answer text SHALL be truncated to at most 200 characters with a trailing ellipsis.

When the outcome is added, dismissed, or already processed, the system SHALL edit the confirmation message keyboard so that the row containing a button whose callback data equals the pressed callback data is replaced by a single status button, and SHALL leave every other row unchanged. The status button SHALL carry the `done` action with the same `<chat_id>`, `<thread_key>`, and `<message_id>` fields, and pressing it SHALL report that the item is already processed without performing any write. When the outcome is record not found or failure, the system SHALL leave the keyboard unchanged so the operator can retry. When no keyboard row matches the pressed callback data, the system SHALL answer the query and skip the keyboard edit.

#### Scenario: Add callback writes mytodo without ask session

- **WHEN** the operator presses the add action on an inbox confirmation item
- **AND** no `ChatAdapter::ask` pending entry exists for that callback
- **THEN** a local personal todo is created with the `[inbox]` multiline template
- **THEN** the corresponding `(chat_id, thread_id, message_id)` is marked `captured`
- **THEN** the callback query is answered with a toast naming the created todo id
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Dismiss callback marks dismissed without todo

- **WHEN** the operator presses the dismiss action on an inbox confirmation item
- **THEN** no new personal todo is created for that message id
- **THEN** that `(chat_id, thread_id, message_id)` is marked `dismissed`
- **THEN** the callback query is answered with a toast reporting the dismissal
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Ask and inbox callbacks do not cross-consume

- **WHEN** a callback payload is an inbox confirmation action
- **THEN** the handler does not remove or complete an unrelated `ask` pending entry

#### Scenario: Repeated press on an already marked triple reports already processed

- **WHEN** the operator presses add or dismiss for a triple already marked `captured` or `dismissed`
- **THEN** no duplicate personal todo is created and the stored status is unchanged
- **THEN** the callback query is answered with a toast reporting that the item is already processed
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Status button performs no write

- **WHEN** the operator presses a status button whose callback data carries the `done` action
- **THEN** no personal todo is created and no stored status is changed
- **THEN** the callback query is answered with a toast reporting that the item is already processed
- **THEN** the keyboard is left unchanged

#### Scenario: Failure keeps the original actions available

- **WHEN** an inbox confirmation action fails while writing the capture log or the personal todo
- **THEN** the callback query is answered with an alert containing the failure reason
- **THEN** the keyboard row for that item keeps its add and dismiss buttons

#### Scenario: Missing capture record reports not found

- **WHEN** the operator presses an inbox confirmation action whose `(chat_id, thread_id, message_id)` has no row in the capture log
- **THEN** no personal todo is created
- **THEN** the callback query is answered with a toast reporting that the message was not found
- **THEN** the keyboard is left unchanged

##### Example: outcome to answer and keyboard mapping

| Outcome | Answer text | Presentation | Keyboard row after the press |
| ------- | ----------- | ------------ | ---------------------------- |
| added with todo id 12 | `已加入待辦 #12` | toast | single button `✅ 已加入待辦 #12` |
| dismissed | `已略過` | toast | single button `⏭ 已略過` |
| already processed | `這則已處理過` | toast | single button `✔ 已處理過` |
| record not found | `找不到這則訊息` | toast | unchanged add and dismiss buttons |
| failed with reason `disk full` | `處理失敗：disk full` | alert | unchanged add and dismiss buttons |

##### Example: only the matching row is replaced

- **GIVEN** a confirmation keyboard whose rows carry callback data `inbox:add:-100123:42:9001` / `inbox:dismiss:-100123:42:9001` and `inbox:add:-100123:42:9002` / `inbox:dismiss:-100123:42:9002`
- **WHEN** the operator presses the button whose callback data is `inbox:dismiss:-100123:42:9001`
- **THEN** the first row becomes a single button whose callback data is `inbox:done:-100123:42:9001`
- **THEN** the second row still carries `inbox:add:-100123:42:9002` and `inbox:dismiss:-100123:42:9002`

