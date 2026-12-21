# inbox-console Specification

## Purpose

The control panel Inbox tool: listing pending candidates and advice, showing their details, adding candidates to todos, dismissing and restoring items, and keeping the selection in the URL.

## Requirements

### Requirement: Inbox list

The Inbox tool SHALL use the list-detail layout. The list column SHALL show the heading `收件匣`, then the digest times in `scheduler.timezone` on two lines, `上次摘要 <time>` on the first and `下一次 <time>` on the second, omitting a line whose time is null, and the groups `待確認 <n>` with the candidates and `建議 <n>` with the advice that are not expired, not added to todos and not of kind `track`, then `追蹤中 <n>` with the open advice of kind `track` that are not added to todos, each row's second line showing `等 <waiting_on> · 期限 <M/D>` when it has a due date or `等 <waiting_on> · 已等 <n> 天` otherwise, not counted as pending and never expired, then `已轉待辦 <n>` with the open advice that were added to todos, each row showing `#<todo id>` and not counted as pending, then an `已過期` group built with a native `details` element that is closed by default and whose summary reads `已過期 <n> · 不計入待處理`. When the `已過期` group is open it SHALL show a `全部略過` button above its rows, outside the `summary` element. Each row SHALL be a button showing the title and the source on single lines, with `aria-current="true"` when selected. When there is no item at all the detail column SHALL show `都處理完了` and the next digest time. When `GET /api/inbox` returns `enabled: false` the detail column SHALL show `收件匣尚未啟用` with a link to Settings › Inbox Rules.

#### Scenario: Expired items are collapsed

- **GIVEN** one pending candidate and one expired candidate
- **WHEN** the Inbox tool opens
- **THEN** `待確認 1` lists the pending candidate
- **AND** the closed `已過期 1 · 不計入待處理` group holds the expired one

#### Scenario: Nothing left

- **GIVEN** no candidate and no advice
- **WHEN** the Inbox tool opens
- **THEN** the detail column shows `都處理完了`

#### Scenario: Dismiss-all control sits inside the open expired group

- **GIVEN** two expired items
- **WHEN** the operator opens the `已過期` group
- **THEN** a `全部略過` button is shown above the expired rows and is not inside the `summary` element

#### Scenario: Digest times on two lines

- **GIVEN** both the last and the next digest times are known
- **WHEN** the Inbox tool opens
- **THEN** `上次摘要 <time>` and `下一次 <time>` are shown on separate lines

#### Scenario: Only the next digest time

- **GIVEN** no digest has run yet and the next digest time is known
- **WHEN** the Inbox tool opens
- **THEN** only the `下一次 <time>` line is shown

#### Scenario: Advice added to todos moves to its own group

- **GIVEN** open advice 197 with `todo_ref` `58` and open advice 198 without a todo
- **WHEN** the Inbox tool opens
- **THEN** advice 198 is under `建議 1` and advice 197 is under `已轉待辦 1` showing `#58`

#### Scenario: Tracked advice has its own group

- **GIVEN** open advice 301 of kind `track` waiting on `王小明` with due date 2026-12-19, and open advice 302 of kind `action`
- **WHEN** the Inbox tool opens
- **THEN** advice 302 is under `建議 1` and advice 301 is under `追蹤中 1` showing `等 王小明 · 期限 12/19`


<!-- @trace
source: inbox-advice-tracking
updated: 2026-12-21
code:
  - application/inbox/command/advice.go
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_state.go
  - database/repository/inbox_advice_todo.go
  - database/repository/inbox_advice_tracking.go
  - docs/subsystems/inbox-advice.md
  - domain/inbox/advice_group.go
  - domain/inbox/advice_reeval.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_state.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_close.go
  - services/inbox/advice_reeval.go
  - services/inbox/advice_tracking.go
  - services/inbox/telegram.go
  - services/inbox/tracking_buttons.go
tests:
  - controllers/inbox/advice_tracking_send_test.go
  - controllers/inbox/advice_tracking_todo_test.go
  - controllers/inbox/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/advice_propose_fields_test.go
  - database/repository/inbox_advice_accept_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_advice_thread_test.go
  - database/repository/inbox_advice_tracking_test.go
  - database/repository/inbox_advice_tracking_todo_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_tracking_todo_test.go
  - services/events/publish_test.go
  - services/inbox/advice_await_test.go
  - services/inbox/advice_own_chat_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_tracking_atomic_test.go
  - services/inbox/advice_tracking_concurrent_test.go
  - services/inbox/advice_tracking_retry_test.go
  - services/inbox/advice_tracking_test.go
  - services/inbox/advice_tracking_todo_test.go
  - services/inbox/autoask_test.go
  - services/inbox/discussion_test.go
  - services/inbox/tracking_owner_test.go
-->

---
### Requirement: Candidate detail and add to todos

The candidate detail SHALL show the label, the source as chat, topic and message time, the message text, `加入待辦` and `略過`. Selecting `加入待辦` SHALL send `POST /api/inbox/candidates/{id}/accept`, show a spinner on the row, change the control to a disabled `加入中…` and show `正在交給大腦整理成待辦，可能要十幾秒；可以先處理其他項目。`, while other items stay selectable. On success the candidate SHALL leave the list and the next item SHALL be selected. On HTTP 502 or 504 the detail SHALL show the error in a red block and restore the control, appending `可稍後重新整理確認結果。` for 504. On HTTP 400 the panel SHALL announce `這則已在 Telegram 處理過` and reload the list.

#### Scenario: Add while browsing

- **GIVEN** an accept request for candidate 1 is pending
- **WHEN** the operator selects advice 20
- **THEN** advice 20 is shown and candidate 1 still shows a spinner

#### Scenario: Sink failure

- **WHEN** accepting candidate 1 returns HTTP 502 with `error` `notion 無回應`
- **THEN** the detail shows `notion 無回應` and `加入待辦` is enabled again

---
### Requirement: Advice detail

The advice detail SHALL show, in order, `建議 #<id>` with the source, the summary, the facts when present, the next step, `待釐清問題 · <n>` with the questions, and the reply draft. Each `[請填入…]` fragment of the draft SHALL be marked with a yellow dashed highlight and the draft heading SHALL show `有 <n> 處要你自己填`. The draft SHALL be inserted as text, never as markup. `複製草稿` SHALL write the full draft to the clipboard and show `已複製` or `複製失敗` in a `role="status"` element next to the control without disabling it.

When the advice `todo_ref` is null the detail SHALL show a `加入待辦` control. Selecting it SHALL send `POST /api/inbox/advice/{id}/accept`, change the control to a disabled `加入中…` and show `正在交給大腦整理成待辦，可能要十幾秒；可以先處理其他項目。`, while other items stay selectable. On success the advice SHALL stay in the list and the detail SHALL replace the control with `已加入待辦 <ref>`. On HTTP 502 or 504 the detail SHALL show the error in a red block and restore the control, appending `可稍後重新整理確認結果。` for 504. On HTTP 400 the panel SHALL reload the list. When the advice `todo_ref` is not null the detail SHALL show `已加入待辦 <ref>` and no `加入待辦` control. The ref SHALL be inserted as text, never as markup.

#### Scenario: Placeholders are counted

- **GIVEN** a draft `小工具預計在 [請填入日期] 上線；舊版我可以在 [請填入日期] 前先給你`
- **WHEN** the advice is selected
- **THEN** two fragments are highlighted and the heading shows `有 2 處要你自己填`

#### Scenario: Clipboard denied

- **WHEN** writing to the clipboard is rejected
- **THEN** the status element shows `複製失敗` and `複製草稿` stays enabled

#### Scenario: Add advice to todos from the detail

- **GIVEN** advice 70 has a null `todo_ref`
- **WHEN** the operator selects `加入待辦` and the API returns `{ ok: true, ref: "#42" }`
- **THEN** the detail shows `已加入待辦 #42` without a `加入待辦` control
- **AND** advice 70 remains in the list

#### Scenario: Already added advice

- **GIVEN** advice 70 has `todo_ref` `#42`
- **WHEN** advice 70 is selected
- **THEN** the detail shows `已加入待辦 #42` and no `加入待辦` control

#### Scenario: Advice add failure

- **WHEN** accepting advice 70 returns HTTP 502 with `error` `notion 無回應`
- **THEN** the detail shows `notion 無回應` in a red block and `加入待辦` is enabled again


<!-- @trace
source: inbox-advice-candidate-dedupe
updated: 2026-11-18
code:
  - src/db/userdata.rs
  - src/settings/handlers.rs
  - src/db/store.rs
  - src/static/js/planning/todos.js
  - src/inbox/classifier.rs
  - src/inbox/digest.rs
  - src/brain.rs
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/planning/overview.js
  - src/static/js/inbox/detail.js
  - src/inbox/advice.rs
  - src/inbox/advice_store.rs
  - src/inbox/runtime.rs
  - src/static/js/planning/calendar.js
  - src/inbox/advice_agent.rs
  - src/db/schema.sql
  - scripts/test-control-panel.cjs
  - src/static/css/pages.css
  - src/inbox/pipeline.rs
  - src/inbox/candidates.rs
-->

---
### Requirement: Dismiss and restore inbox items

`略過` on a candidate SHALL send the candidate dismiss request, remove the item from the list, select the next item and show the shared undo notice `已略過「<title>」` with `復原` for about 6 seconds. An advice SHALL instead offer two side-by-side buttons, `已處理` and `不需要`, in place of `略過`; each SHALL send the advice dismiss request with the reason `handled` or `not_needed`, remove the item from the list, select the next item and show the shared undo notice `已標為已處理「<title>」` or `已標為不需要「<title>」` with `復原` for about 6 seconds. `復原` SHALL send the matching restore request and put the item back. The notice countdown SHALL pause while focus is inside the notice and restart when focus leaves it.

#### Scenario: Undo a dismiss

- **WHEN** the operator dismisses candidate 1 and selects `復原`
- **THEN** the panel sends `POST /api/inbox/candidates/1/restore` and candidate 1 is listed again

#### Scenario: Mark an advice as handled and undo

- **WHEN** the operator selects `已處理` on advice 20
- **THEN** the panel sends `POST /api/inbox/advice/20/dismiss` with `{"reason":"handled"}` and the notice reads `已標為已處理「<title>」`
- **WHEN** the operator selects `復原`
- **THEN** the panel sends `POST /api/inbox/advice/20/restore` and advice 20 is listed again

#### Scenario: Advice has no plain dismiss

- **WHEN** the operator opens the detail of an open advice
- **THEN** it shows `已處理` and `不需要` and no `略過`

#### Scenario: Focus keeps the notice

- **GIVEN** the undo notice is shown
- **WHEN** focus moves to `復原` and stays for 8 seconds
- **THEN** the notice is still shown


<!-- @trace
source: advice-dismiss-reason
updated: 2026-12-15
code:
  - wails-update-1373256744/telebrain-desktop-v0.31.0-windows-amd64.exe
-->

---
### Requirement: Selected inbox item in the URL

The panel SHALL record the selected item as `section=candidate-<id>` or `section=advice-<id>` with `view=inbox`. Opening such a URL SHALL select that item, opening the `已過期` group when the item is expired. An unknown section SHALL select the first item. New items from polling SHALL be added without changing the selection.

#### Scenario: Reload keeps the selection

- **GIVEN** advice 20 is selected
- **WHEN** the operator reloads the page
- **THEN** advice 20 is selected

---
### Requirement: Advice discussion panel

The advice detail SHALL show a discussion panel titled `和大腦討論 #<id>` with the message count and the note `與 Telegram 的「建議 #<id>」同一串，兩邊同步`. The message area SHALL have a fixed height, scroll internally, start at the newest message, and group messages under date separators reading `今天`, `昨天` or `M/D` in `scheduler.timezone`. User messages SHALL appear on one side and brain messages on the other, each with its time and `Telegram` or `控制台`, inserted as text. With no messages the panel SHALL show the empty-state note. While the panel is open the panel SHALL refresh the thread with the shell poll; when new messages arrive and the area was at the bottom it SHALL stay at the bottom, otherwise it SHALL keep its position and show `有新訊息`, which scrolls to the bottom. Candidates SHALL NOT show the panel. At narrow widths the panel SHALL wrap below the detail.

#### Scenario: Messages grouped by date

- **GIVEN** a thread with a message from yesterday and two from today
- **WHEN** the advice is selected
- **THEN** the panel shows `昨天` above the first message and `今天` above the other two

#### Scenario: Reading history keeps its place

- **GIVEN** the operator scrolled up in the message area
- **WHEN** a new brain message arrives from polling
- **THEN** the scroll position is unchanged and `有新訊息` is shown

---
### Requirement: Send a message from the discussion panel

The panel SHALL offer a labelled multi-line input `回覆建議 #<id>` with a `送出` button. Enter without Shift SHALL send and Shift+Enter SHALL insert a line break; Enter SHALL NOT send while an input method is composing, detected by `isComposing` or key code 229. Blank input SHALL NOT be sent. Sending SHALL post `POST /api/inbox/advice/{id}/messages`, clear the input on HTTP 202 and show `大腦思考中，可以先去處理其他項目` in the discussion of that advice until a newer brain message appears or its thread is no longer busy. The note SHALL NOT be shown in the discussion of another advice. A failed send SHALL show the error in the panel and keep the input.

#### Scenario: Enter while composing

- **GIVEN** the operator is composing Chinese text with an input method
- **WHEN** Enter is pressed to confirm a candidate
- **THEN** no message is sent and the input keeps its text

#### Scenario: Send and wait

- **WHEN** the operator sends `舊版週五可以先給`
- **THEN** the panel posts it, clears the input and shows the thinking note
- **AND** the note disappears when the brain answer arrives

#### Scenario: Note stays with its advice

- **GIVEN** the operator sent a message in `#12` and the brain is still answering it
- **WHEN** the operator opens `#15`
- **THEN** the discussion of `#15` shows no thinking note
- **AND** opening `#12` again shows the note


<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->

---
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


<!-- @trace
source: advice-propose-fields
updated: 2026-12-05
code:
  - CHANGELOG.md
-->

---
### Requirement: Answered questions

Each open question whose index has an answer in the thread SHALL show `✓ 已回答` after it and the answer below it.

#### Scenario: One answered question

- **GIVEN** three questions and an answer for index 1
- **WHEN** the advice is selected
- **THEN** only the second question shows `✓ 已回答` with its answer

---
### Requirement: Dismiss all expired inbox items

Selecting `全部略過` SHALL open an accessible confirmation dialog with `role="alertdialog"` reading `略過 <n> 則過期項目？` with `全部略過` and `取消`; the dialog SHALL move focus inside, close on Escape and return focus to the `全部略過` button. On confirmation the panel SHALL send the existing dismiss request for every expired candidate and advice listed at that moment, one at a time, disable `全部略過` while sending, and remove each item from the list as its request succeeds. Items that are not expired SHALL NOT be dismissed. When every request succeeds the panel SHALL show the shared undo notice `已略過 <n> 則過期項目` with `復原`; `復原` SHALL send the matching restore request for each item dismissed in that batch and put them back. When some requests fail the failed items SHALL stay in the `已過期` group, the notice SHALL read `已略過 <n> 則，<m> 則失敗` and `復原` SHALL restore only the dismissed ones. When the selected item is dismissed the next remaining item SHALL be selected, or the detail column SHALL show `都處理完了` when none remain.

#### Scenario: Dismiss all expired items

- **GIVEN** one pending candidate, one expired candidate and one expired advice
- **WHEN** the operator selects `全部略過` and confirms
- **THEN** the panel sends `POST /api/inbox/candidates/<id>/dismiss` and `POST /api/inbox/advice/<id>/dismiss` for the two expired items only
- **AND** the `已過期` group is gone and the pending candidate is still listed
- **AND** the notice reads `已略過 2 則過期項目`

#### Scenario: Undo the batch

- **GIVEN** two expired items were dismissed with `全部略過`
- **WHEN** the operator selects `復原`
- **THEN** the panel sends the restore request for both items and both are listed in the `已過期` group again

#### Scenario: Cancel keeps everything

- **WHEN** the operator selects `全部略過` and then `取消` or presses Escape
- **THEN** no dismiss request is sent and focus returns to `全部略過`

#### Scenario: Partial failure

- **GIVEN** three expired items and the dismiss request for one of them returns HTTP 500
- **WHEN** the operator confirms `全部略過`
- **THEN** the failed item stays in the `已過期` group
- **AND** the notice reads `已略過 2 則，1 則失敗`

<!-- @trace
source: inbox-dismiss-all-expired
updated: 2026-11-17
code:
  - src/static/css/pages.css
  - src/static/js/inbox/list.js
  - scripts/test-control-panel.cjs
  - src/static/js/inbox/detail.js
-->

---
### Requirement: Informational Advice label

The inbox list row and the Advice detail heading SHALL show a `知會` label for an Advice of kind `fyi` and a `追蹤` label for an Advice of kind `track`. In the detail heading of an open Advice the kind label (`知會`, `待辦` or `追蹤`) SHALL be a button that opens a choice of the other two kinds and switches the kind through `POST /api/inbox/advice/{id}/kind`, after which the label and the action row follow the new kind. The detail of an open tracked Advice SHALL show 等誰, 等什麼 and 期限 with an edit action saved through `POST /api/inbox/advice/{id}/tracking`, and the actions `催` (fills the reply box with the nudge draft) and `結案` (dismisses with reason `handled`). The toast after saving a memo for a `fyi` Advice SHALL read `已記下 #<id> · 卡片已收進已處理` with undo.

#### Scenario: Informational Advice shows its label

- **WHEN** the inbox lists an Advice of kind `fyi`
- **THEN** its list row and its detail heading show `知會`

#### Scenario: Owner turns an informational Advice into an action

- **GIVEN** the detail of an open `fyi` Advice
- **WHEN** the owner clicks the `知會` label and chooses `待辦`
- **THEN** the kind API is called with `action`
- **AND** the label reads `待辦` and `加入待辦` becomes the primary button

#### Scenario: Adding to todos switches the action row

- **GIVEN** the detail of an open `fyi` Advice
- **WHEN** the owner presses `加入待辦` and it succeeds
- **THEN** the label reads `待辦` and pressing `記下來` later keeps the Advice in the list

#### Scenario: Nudge fills the reply box

- **GIVEN** the detail of an open `track` Advice
- **WHEN** the owner presses `催`
- **THEN** the reply box holds a draft starting with `（助理代問）` and nothing is sent until the owner presses send


<!-- @trace
source: inbox-advice-tracking
updated: 2026-12-21
code:
  - application/inbox/command/advice.go
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_state.go
  - database/repository/inbox_advice_todo.go
  - database/repository/inbox_advice_tracking.go
  - docs/subsystems/inbox-advice.md
  - domain/inbox/advice_group.go
  - domain/inbox/advice_reeval.go
  - domain/inbox/advice_repository.go
  - domain/inbox/advice_state.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_close.go
  - services/inbox/advice_reeval.go
  - services/inbox/advice_tracking.go
  - services/inbox/telegram.go
  - services/inbox/tracking_buttons.go
tests:
  - controllers/inbox/advice_tracking_send_test.go
  - controllers/inbox/advice_tracking_todo_test.go
  - controllers/inbox/controller_test.go
  - database/repository/advice_follows_todo_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/advice_propose_fields_test.go
  - database/repository/inbox_advice_accept_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/inbox_advice_memo_test.go
  - database/repository/inbox_advice_test.go
  - database/repository/inbox_advice_thread_test.go
  - database/repository/inbox_advice_tracking_test.go
  - database/repository/inbox_advice_tracking_todo_test.go
  - database/repository/inbox_decision_test.go
  - domain/inbox/advice_tracking_todo_test.go
  - services/events/publish_test.go
  - services/inbox/advice_await_test.go
  - services/inbox/advice_own_chat_test.go
  - services/inbox/advice_todo_follow_test.go
  - services/inbox/advice_tracking_atomic_test.go
  - services/inbox/advice_tracking_concurrent_test.go
  - services/inbox/advice_tracking_retry_test.go
  - services/inbox/advice_tracking_test.go
  - services/inbox/advice_tracking_todo_test.go
  - services/inbox/autoask_test.go
  - services/inbox/discussion_test.go
  - services/inbox/tracking_owner_test.go
-->

---
### Requirement: Advice memo draft and save

The Advice detail SHALL show a memo draft card below the reply draft and above the action row when the Advice has a memo and no saved memory: its title, content, tag, expiry (`永久` or the date), a note that the content comes from the inbox and must be checked, and, when related memories exist, a choice between `新增一筆` (default) and `取代 #id <title>` for each related memory (expired ones marked) excluding memories saved from this Advice. A pencil button SHALL turn the card into an in-place form for title, tag (suggestions from used tags), content, and expiry (+1 week, +1 month, permanent shortcuts); finishing the edit SHALL change only the draft on screen. While the Advice has no saved memory, for kind `fyi` the action row SHALL be `記下來` (primary), `加入待辦`, and dismiss; for kind `action` it SHALL be `加入待辦` (primary), `記下來`, and dismiss. Pressing `記下來` without a memo SHALL open the same form prefilled with the summary (first 60 characters) as title, the summary and facts as content, and the filled tag. Pressing `記下來` SHALL send the draft (and the chosen `replace_id`) to `POST /api/inbox/advice/{id}/memo`. After saving, a `fyi` Advice SHALL leave the pending list with a toast `已記下 #<id>` whose undo restores the Advice and keeps the memory. When the Advice has saved memories, the detail SHALL instead show, in id order, one green `已記下 #<id>` card per memory with the stored title, content, tag, and expiry and a `在情境頁查看` link to that memory (or `這筆記憶已刪除` when it no longer exists), SHALL hide the draft card, and SHALL omit `記下來` from the action row; the last saved card SHALL offer `再記一筆`, which opens the memo form prefilled from the draft (or the summary) and adds another saved card after saving. An error SHALL be shown in the card or form without losing the draft.

#### Scenario: Informational memo is saved in one press

- **GIVEN** the detail of a `fyi` Advice with a memo
- **WHEN** the owner presses `記下來`
- **THEN** the memo is posted with `新增一筆`
- **AND** the Advice leaves the pending list and a toast shows `已記下 #<id>` with undo

#### Scenario: Owner edits the draft and replaces an old memory

- **GIVEN** the memo card lists related memory 17 as expired
- **WHEN** the owner edits the title, chooses `取代 #17`, and presses `記下來`
- **THEN** the request carries the edited title and `replace_id = 17`

#### Scenario: Action Advice without memo opens a prefilled form

- **GIVEN** an `action` Advice without memo
- **WHEN** the owner presses `記下來`
- **THEN** a form opens with the summary as title and the summary and facts as content

#### Scenario: Saved action Advice shows the stored memory

- **GIVEN** an `action` Advice whose memo was saved as memory 233 with title `ACME 採購窗口改為 Cathy` and tag `ACME`
- **WHEN** the owner opens its detail
- **THEN** a green `已記下 #233` card shows that title, its content, `# ACME`, and its expiry
- **AND** no memo draft card is shown and the action row has no `記下來`

#### Scenario: Saving another memory adds a card

- **GIVEN** the detail shows saved memory 233
- **WHEN** the owner presses `再記一筆`, edits the title, and presses `記下來`
- **THEN** a new memory is posted and a second `已記下` card appears after #233

#### Scenario: Deleted saved memory

- **GIVEN** an Advice whose saved memory 233 has been deleted from the memory section
- **WHEN** the owner opens its detail
- **THEN** the saved card reads `已記下 #233（這筆記憶已刪除）`


<!-- @trace
source: memo-saved-card
updated: 2026-12-06
code:
  - CHANGELOG.md
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/js/inbox/detail.js
  - views/js/inbox/memo.js
  - views/mini/inbox.js
  - views/mini/mini.css
-->

---
### Requirement: Related section in Advice detail

The Advice detail SHALL end with a `相關 · n` section from `GET /api/inbox/advice/{id}/related` listing related memories and Advice, each marked `記憶` or `卡片` with its reason, expired or handled items dimmed. Clicking a memory SHALL expand its full content in place; clicking an Advice that is in the inbox list SHALL select that Advice, and clicking a handled Advice (not in the list) SHALL expand its full summary in place, dimmed and marked `已處理`. The section SHALL be absent when nothing is related.

#### Scenario: Related section expands a memory

- **GIVEN** the related API returns memory 198 and Advice 209
- **WHEN** the owner opens the Advice detail and clicks memory 198
- **THEN** the section shows `相關 · 2` and memory 198's content expands below it

#### Scenario: No related items hides the section

- **WHEN** the related API returns no memory and no Advice
- **THEN** the Advice detail has no related section

<!-- @trace
source: inbox-advice-memo
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - application/inbox/command/advice_thread.go
  - application/inbox/command/save_advice_memo.go
  - application/inbox/query/list.go
  - application/inbox/query/related.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_todo.go
  - database/repository/memory.go
  - docs/design/frontend.md
  - domain/inbox/advice_analysis.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_format.go
  - domain/inbox/advice_memo.go
  - domain/inbox/advice_proposal.go
  - domain/inbox/advice_reeval.go
  - domain/inbox/advice_related.go
  - domain/inbox/advice_repository.go
  - domain/memory/details.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/advice.go
  - services/inbox/advice_reeval.go
  - services/mcp/advice_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - views/css/pages.css
  - views/css/tokens.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/list.js
  - views/js/inbox/memo.js
tests:
  - application/inbox/query/list_test.go
  - contract-tests/inbox_advice_memo_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_memo_test.go
  - domain/inbox/advice_analysis_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_memo_test.go
  - domain/inbox/advice_related_test.go
  - services/brain/advice_test.go
  - services/inbox/advice_await_test.go
  - services/inbox/advice_memo_test.go
  - services/inbox/advice_test.go
  - services/mcp/advice_tools_test.go
  - services/mcp/short_lived_test.go
-->