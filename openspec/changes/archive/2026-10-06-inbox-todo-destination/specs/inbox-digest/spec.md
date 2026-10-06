## MODIFIED Requirements

### Requirement: Digest asks confirmation via bot home before mytodo

After analysis, the system SHALL send a confirmation list to the operator through the existing bot to the configured home chat or home thread. The message SHALL start with `Inbox 待確認（<YYYY-MM-DD> <HHmm>–<HHmm> <timezone>）`. Each candidate SHALL be shown with a `candidate_label` of the form `[<chat_label>] <sender_label>: <excerpt>` (chat/sender fallbacks and 100-character excerpt / media token rules as in the design decision), a secondary line `話題: <thread_label>`, and inline actions to add to the configured todo destination or dismiss. The system SHALL NOT write to the todo destination for a candidate until the operator selects the add action. On add, the content passed to the destination SHALL be exactly the multiline template:

```text
[inbox] <chat_title_or_id> (<chat_id>)
thread: <thread_title_or_id_or_-> (<thread_id_or_null>)
from: <sender_label>
msg: <message_id>
id: <chat_id>:<thread_key>:<message_id>
---
<body>
```

with `thread: — (null)` when `thread_id` is null, and `thread_key` equal to the `thread_id` string or `_` when `thread_id` is null. The configured destination is `mytodo` unless the operator selected another destination. This inbox path SHALL route confirmed items only to the configured destination and SHALL NOT call Notion `create_task` for them.

#### Scenario: Confirm list is delivered on bot home

- **WHEN** a digest produces one or more candidates
- **THEN** the bot sends a confirmation message to the operator home destination whose first line matches the `Inbox 待確認（` prefix form
- **THEN** each candidate has a `candidate_label` line, a `話題:` line, and inline actions for add and dismiss

#### Scenario: Candidate label uses title and excerpt

- **WHEN** a candidate is from chat title `客戶群`, sender `小美`, text `請幫我改一下正式環境的權限設定謝謝`
- **THEN** `candidate_label` is `[客戶群] 小美: 請幫我改一下正式環境的權限設定謝謝` truncated to at most 150 characters with an ellipsis when needed
- **AND** the excerpt portion before any final label truncation is at most 100 characters plus an ellipsis when the source text is longer

#### Scenario: Add writes structured content to the destination and marks captured

- **WHEN** the operator presses the add action for a candidate
- **AND** the configured destination returns a ref
- **THEN** the destination receives content matching the multiline `[inbox]` template including chat title or id, thread line, `from`, `msg`, `id`, and body
- **THEN** that `(chat_id, thread_id, message_id)` is marked `captured`
- **THEN** Notion task creation is not invoked for that item

##### Example: content for a forum topic

- **GIVEN** chat `-100123` title `客戶群`, thread `42` title `權限`, sender `小美`, message id `9001`, body `請改權限`
- **THEN** content is:

```text
[inbox] 客戶群 (-100123)
thread: 權限 (42)
from: 小美
msg: 9001
id: -100123:42:9001
---
請改權限
```

#### Scenario: Dismiss marks dismissed without a destination write

- **WHEN** the operator presses the dismiss action for a candidate
- **THEN** no destination write occurs for that message id
- **THEN** that `(chat_id, thread_id, message_id)` is marked `dismissed`

#### Scenario: Duplicate callback is idempotent

- **WHEN** the operator presses add or dismiss for a `(chat_id, thread_id, message_id)` already marked `captured` or `dismissed`
- **THEN** the system does not write to the destination again
- **THEN** the handler completes without error from the operator's perspective

### Requirement: Inbox confirmation callbacks are independent of ask timeouts

Inbox confirmation inline actions SHALL be handled by a dedicated callback path that does not use the timed `ChatAdapter::ask` oneshot map. Choosing add SHALL write the multiline `[inbox]` content to the configured todo destination and, only after the destination returned a ref, mark the triple `captured`. Choosing dismiss SHALL mark `dismissed` without writing to the destination. Duplicate callbacks for an already marked triple SHALL be idempotent. These actions SHALL NOT call Notion `create_task`.

The system SHALL answer an inbox confirmation callback query only after the corresponding action has finished, and the answer text SHALL report the outcome: added together with the destination ref, dismissed, already processed, being processed, record not found, or failed together with the reason. A failure outcome SHALL be presented as an alert; every other outcome SHALL be presented as a toast. Answer text SHALL be truncated to at most 200 characters with a trailing ellipsis.

When the outcome is added, dismissed, or already processed, the system SHALL edit the confirmation message keyboard so that the row containing a button whose callback data equals the pressed callback data is replaced by a single status button, and SHALL leave every other row unchanged. The status button SHALL carry the `done` action with the same `<chat_id>`, `<thread_key>`, and `<message_id>` fields, and pressing it SHALL report that the item is already processed without performing any write. When the outcome is being processed, record not found, or failure, the system SHALL leave the keyboard unchanged so the operator can retry. When no keyboard row matches the pressed callback data, the system SHALL answer the query and skip the keyboard edit.

#### Scenario: Add callback writes the destination without ask session

- **WHEN** the operator presses the add action on an inbox confirmation item
- **AND** no `ChatAdapter::ask` pending entry exists for that callback
- **AND** the configured destination returns ref `12`
- **THEN** the destination receives the `[inbox]` multiline content
- **THEN** the corresponding `(chat_id, thread_id, message_id)` is marked `captured`
- **THEN** the callback query is answered with a toast naming ref `12`
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Dismiss callback marks dismissed without a destination write

- **WHEN** the operator presses the dismiss action on an inbox confirmation item
- **THEN** no destination write occurs for that message id
- **THEN** that `(chat_id, thread_id, message_id)` is marked `dismissed`
- **THEN** the callback query is answered with a toast reporting the dismissal
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Ask and inbox callbacks do not cross-consume

- **WHEN** a callback payload is an inbox confirmation action
- **THEN** the handler does not remove or complete an unrelated `ask` pending entry

#### Scenario: Repeated press on an already marked triple reports already processed

- **WHEN** the operator presses add or dismiss for a triple already marked `captured` or `dismissed`
- **THEN** no destination write occurs and the stored status is unchanged
- **THEN** the callback query is answered with a toast reporting that the item is already processed
- **THEN** that item's keyboard row becomes a single status button carrying the `done` action

#### Scenario: Status button performs no write

- **WHEN** the operator presses a status button whose callback data carries the `done` action
- **THEN** no destination write occurs and no stored status is changed
- **THEN** the callback query is answered with a toast reporting that the item is already processed
- **THEN** the keyboard is left unchanged

#### Scenario: Failure keeps the original actions available

- **WHEN** an inbox confirmation action fails while writing the capture log or the destination
- **THEN** the callback query is answered with an alert containing the failure reason
- **THEN** the record is not marked `captured`
- **THEN** the keyboard row for that item keeps its add and dismiss buttons

#### Scenario: Press while the destination write is running reports being processed

- **WHEN** the operator presses add for a triple whose destination write is still running
- **THEN** no second destination write starts
- **THEN** the callback query is answered with a toast reporting that the item is being processed
- **THEN** the keyboard is left unchanged

#### Scenario: Missing capture record reports not found

- **WHEN** the operator presses an inbox confirmation action whose `(chat_id, thread_id, message_id)` has no row in the capture log
- **THEN** no destination write occurs
- **THEN** the callback query is answered with a toast reporting that the message was not found
- **THEN** the keyboard is left unchanged

##### Example: outcome to answer and keyboard mapping

| Outcome | Answer text | Presentation | Keyboard row after the press |
| ------- | ----------- | ------------ | ---------------------------- |
| added with ref `12` | `已加入待辦 #12` | toast | single button `✅ 已加入待辦 #12` |
| added with ref `https://notion.example/p1` | `已加入待辦 https://notion.example/p1` | toast | single button `✅ 已加入待辦 https://notion.example/p1` |
| dismissed | `已略過` | toast | single button `⏭ 已略過` |
| already processed | `這則已處理過` | toast | single button `✔ 已處理過` |
| being processed | `處理中` | toast | unchanged add and dismiss buttons |
| record not found | `找不到這則訊息` | toast | unchanged add and dismiss buttons |
| failed with reason `disk full` | `處理失敗：disk full` | alert | unchanged add and dismiss buttons |

##### Example: only the matching row is replaced

- **GIVEN** a confirmation keyboard whose rows carry callback data `inbox:add:-100123:42:9001` / `inbox:dismiss:-100123:42:9001` and `inbox:add:-100123:42:9002` / `inbox:dismiss:-100123:42:9002`
- **WHEN** the operator presses the button whose callback data is `inbox:dismiss:-100123:42:9001`
- **THEN** the first row becomes a single button whose callback data is `inbox:done:-100123:42:9001`
- **THEN** the second row still carries `inbox:add:-100123:42:9002` and `inbox:dismiss:-100123:42:9002`
