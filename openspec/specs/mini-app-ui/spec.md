# mini-app-ui Specification

## Purpose

The phone Mini App opened inside Telegram: calendar, todos, and inbox screens on top of the Mini App gateway, sharing pure front-end logic with the desktop console.

## Requirements

### Requirement: Shared front-end logic

Pure front-end logic used by both the desktop console and the Mini App (Taiwan timezone and date formatting, month week calculation, the todo store, icons, draft diffing, memo validation, element creation, and the inbox advice grouping, proposal comparison, tracking input check, send destination text and discussion commands) SHALL live in `views/js/shared/`, loaded first by both; moving it SHALL NOT change desktop behavior. Shared files SHALL NOT read desktop page state.

#### Scenario: Desktop behavior is unchanged after moving shared logic

- **WHEN** the shared logic is moved and the desktop view tests run
- **THEN** every existing desktop scenario passes

---
### Requirement: Mini App start and session

Opened inside Telegram, the Mini App SHALL call `Telegram.WebApp.ready()` and `expand()`, exchange `Telegram.WebApp.initData` for a token at `/mini/api/session`, keep the token only in memory, refresh it when less than 10 minutes remain, and attach it to every API call; images SHALL be fetched with the token and shown as `blob:` URLs. Without init data it SHALL show `請從 Telegram 打開` and call no API; when the session cannot be obtained or refreshed it SHALL show `請關閉後重新打開 Mini App`. It SHALL follow the Telegram theme colors and theme changes.

#### Scenario: Opened outside Telegram

- **WHEN** the Mini App page is opened without Telegram init data
- **THEN** it shows `請從 Telegram 打開` and sends no API request

#### Scenario: Token is refreshed before expiry

- **GIVEN** a token expiring in 9 minutes
- **WHEN** the refresh check runs
- **THEN** `/mini/api/session/refresh` is called and later requests use the new token

#### Scenario: Session limit reached

- **WHEN** refresh answers 401
- **THEN** the Mini App shows `請關閉後重新打開 Mini App`


<!-- @trace
source: mini-app-ui
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/core/state.js
  - views/js/data/memory.js
  - views/js/inbox/detail.js
  - views/js/inbox/memo.js
  - views/js/planning/date.js
  - views/js/planning/todo-store.js
  - views/js/schedule/rule.js
  - views/js/shared/advice-memo.js
  - views/js/shared/date.js
  - views/js/shared/draft-diff.js
  - views/js/shared/icons.js
  - views/js/shared/timezone.js
  - views/js/shared/todo-store.js
  - views/js/shell/icons.js
  - views/mini/api.js
  - views/mini/app.js
  - views/mini/calendar.js
  - views/mini/inbox.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/placeholder.js
  - views/mini/sheet.js
  - views/mini/thread.js
  - views/mini/todos.js
tests:
  - contract-tests/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - views/mini_embed_test.go
-->

---
### Requirement: Mini App calendar tab

The calendar tab SHALL show a month or week grid switchable by a segmented control, mark days with items, and list the selected day's todos and schedules with time and title. Schedules and todos that are neither done nor cancelled SHALL come from `/mini/api/calendar`; done todos SHALL instead come from `/mini/api/todos/completed` for the same date range and appear on their completion date at their completion time (or all day), marked with ✓; done and cancelled todos SHALL NOT appear on their due dates, and cancelled todos SHALL NOT appear at all. The selected day's list SHALL include every open or doing todo whose span covers that day. A day SHALL be marked when it has a schedule, a done todo's completion, or an open or doing todo's `span_start` or due date; the other days inside a span SHALL NOT be marked for it. Loading the calendar's completed todos SHALL NOT change the completed list of the todos tab. Each listed todo SHALL show a status label on the right: `已完成` (green) for done, `逾期` (red) for a todo that is not done and whose due date is before today in Taiwan time, `進行中` (teal) for in progress, and `未開始` (grey) otherwise; schedules SHALL keep the `排程` label. Tapping a todo SHALL open its edit sheet and schedules SHALL be read-only.

Above the grid the tab SHALL show an in-progress block about today, whatever day is selected. It SHALL list each doing todo with `phase` `in_progress`, oldest start first, with the text `第 N 天，還剩 M 天` where N counts today as a day of the span from its start and M is the days from today to the due date, `第 N 天，今天截止` when the due date is today, `第 N 天，逾期 K 天` in red when the due date is K days before today, and `第 N 天，沒有截止日` when it has no due date. Under the heading `該開始了` it SHALL list each open todo with `phase` `should_start` with its start date as `M/D 預定開始`, adding `逾期 K 天` in red when its due date is K days before today. Tapping a todo in the block SHALL open its edit sheet. When neither list has a todo, the block SHALL NOT be shown.

#### Scenario: Selecting a day lists its items

- **GIVEN** the calendar API returns a todo at 14:00 and a schedule at 18:00 on 2026-12-11
- **WHEN** the owner taps 11 in the December month grid
- **THEN** the list under the grid shows both items in time order

#### Scenario: Done todo moves to its completion day

- **GIVEN** a todo due 2026-12-11 that was completed on 2026-12-06 at 09:30
- **WHEN** the owner views December
- **THEN** 12/6 lists it at 09:30 with ✓
- **AND** 12/11 does not list it

#### Scenario: Done todo without due date appears on its completion day

- **GIVEN** a todo without due date completed on 2026-12-05
- **WHEN** the owner selects 12/5
- **THEN** it is listed with ✓ and 12/5 is marked

#### Scenario: Cancelled todo is hidden

- **GIVEN** the calendar API returns a todo on 2026-12-10 whose status is cancelled
- **WHEN** the owner selects 12/10
- **THEN** that todo is not listed

#### Scenario: Todos show their status labels

- **GIVEN** today is 2026-12-06 and on 2026-12-03 there are a done todo, an open todo due that day, a doing todo due that day, and a schedule
- **WHEN** the owner selects 12/3
- **THEN** the rows show `已完成`, `逾期`, `逾期`, and `排程` respectively

#### Scenario: Future todos show not started or in progress

- **GIVEN** on 2026-12-08 an open todo and a doing todo are due
- **WHEN** the owner selects 12/8
- **THEN** the rows show `未開始` and `進行中`

#### Scenario: Selected day lists covering todos

- **GIVEN** a doing todo spanning 2026-12-15 to 2026-12-18
- **WHEN** the owner selects 12/16
- **THEN** the todo is listed with `進行中`
- **AND** 12/15 and 12/18 are marked and 12/16 and 12/17 are not marked for it

#### Scenario: In-progress block counts the days

- **GIVEN** today is 2026-12-16 and doing todos A spanning 12/15 to 12/18, B started 12/14 with no due date, and C started 12/10 and due 12/13
- **WHEN** the calendar tab is shown with 12/20 selected
- **THEN** the in-progress block lists C with `第 7 天，逾期 3 天`, B with `第 3 天，沒有截止日`, and A with `第 2 天，還剩 2 天`

#### Scenario: Should-start list

- **GIVEN** today is 2026-12-16 and an open todo with `phase` `should_start`, start 2026-12-15 and due 2026-12-18
- **WHEN** the calendar tab is shown
- **THEN** the block lists it under `該開始了` with `12/15 預定開始`

#### Scenario: No block when nothing is in progress

- **GIVEN** no todo is doing and no open todo has a start that has passed
- **WHEN** the calendar tab is shown
- **THEN** no in-progress block is shown


<!-- @trace
source: calendar-todo-span
updated: 2026-12-17
code:
  - application/calendar/query/calendar.go
  - controllers/calendar/controller.go
  - domain/todo/span.go
  - domain/todo/when.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/shared/date.js
  - views/js/shared/todo-store.js
  - views/mini/calendar.js
  - views/mini/mini.css
tests:
  - application/calendar/unit_test/query/calendar_test.go
  - application/todo/unit_test/command/update_todo_test.go
  - contract-tests/console_api_batch11_test.go
  - controllers/calendar/controller_test.go
  - domain/todo/span_test.go
  - domain/todo/when_test.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
-->

---
### Requirement: Mini App todos tab

The todos tab SHALL group open todos by due date (today, this week, later, no due date) with completed todos collapsed until opened; opened, the completed section SHALL load the last 7 days through `/mini/api/todos/completed`, group them by completion date (`今天`, `昨天`, then `M/D（週）`) newest first, and end with `顯示更早` which loads the previous 7 days and appends them; within a group, todos in progress (`doing`) SHALL come first and show a half-filled circle and a `進行中` label. Tapping the circle SHALL complete a todo (from not started or in progress) through `PATCH /mini/api/todos/:id` and restore it with an error on failure; tapping a row SHALL open an edit sheet for title, due date (date only, no time field, like the desktop editor), type, and notes with a confirmed cancel action; saving SHALL send `due_at` only when the date changed, so an existing due time is kept; for an existing todo that is not cancelled the sheet SHALL show a status control `未開始`／`進行中`／`已完成` whose selection SHALL be saved immediately through `PATCH /mini/api/todos/:id`, stay disabled while saving, update the list on success, and revert with an error in the sheet on failure; a floating add button SHALL open the same sheet for a new todo without the status control.

#### Scenario: Completing a todo

- **WHEN** the owner taps the circle of an open todo
- **THEN** a PATCH marks it done and it moves to the completed group

#### Scenario: Failed completion is reverted

- **WHEN** the PATCH fails
- **THEN** the todo returns to its group and an error is shown

#### Scenario: Todo in progress is marked and listed first

- **GIVEN** today's group holds `回覆 Ben 報價單` (open) and `備 v2.3 release note` (doing)
- **WHEN** the todos tab is shown
- **THEN** `備 v2.3 release note` is first in the group with a half-filled circle and a `進行中` label

#### Scenario: Status changed from the sheet is saved at once

- **GIVEN** the edit sheet of an open todo
- **WHEN** the owner taps `進行中`
- **THEN** a PATCH with status `doing` is sent without pressing save
- **AND** the list shows the todo with the `進行中` label

#### Scenario: Failed status change reverts the control

- **GIVEN** the edit sheet of an open todo
- **WHEN** the owner taps `進行中` and the PATCH fails
- **THEN** `未開始` is selected again and an error is shown in the sheet

#### Scenario: Completed todos are grouped by day for the last week

- **GIVEN** today is 2026-12-06 and todos were completed on 12-06, 12-05, 12-03, and 11-20
- **WHEN** the owner opens the completed section
- **THEN** the request covers 2026-11-30 to 2026-12-06 and the groups read `今天`, `昨天`, `12/3（四）`
- **AND** the 11-20 todo is not listed until `顯示更早` is pressed enough times to reach it

#### Scenario: Show earlier appends the previous week

- **GIVEN** the completed section shows 2026-11-30 to 2026-12-06
- **WHEN** the owner presses `顯示更早`
- **THEN** a request for 2026-11-23 to 2026-11-29 is sent and its groups are appended below

#### Scenario: New todo has no status control

- **WHEN** the owner opens the add sheet
- **THEN** the sheet has no status control

#### Scenario: Edit sheet has no due time field

- **GIVEN** a todo due 2026-12-08 at 17:00
- **WHEN** the owner opens its edit sheet, changes only the title, and saves
- **THEN** the sheet shows the due date without a time field
- **AND** the PATCH carries the new title and no `due_at`


<!-- @trace
source: mini-todo-date-only
updated: 2026-12-06
code:
  - CHANGELOG.md
  - scripts/test-mini.cjs
  - views/mini/mini.css
  - views/mini/todos.js
-->

---
### Requirement: Mini App inbox tab

The inbox tab SHALL list pending, tracked and added-to-todo Advice with their `知會`/`待辦`/`追蹤` label, the tracked ones in a `追蹤中` group between the pending and added-to-todo groups showing whom they wait on and the due date or days waited, not counted as pending and never expired. The Advice detail SHALL show the card content (summary, facts, next step, questions, copyable reply draft, photos), the memo draft card with edit sheet (title, tag with suggestions, content, expiry shortcuts) and new/replace choice (excluding memories saved from this Advice), the related section, a tappable kind label that offers the other two kinds, for a tracked Advice the tracking (等誰, 等什麼, 期限) with an edit sheet, a pending proposal box with adopt and keep, and a fixed bottom bar with discussion, the kind-dependent primary and secondary actions (`記下來` or `加入待辦`, or `催` and `結案` for a tracked Advice), and dismiss. Saving a memo for an informational Advice SHALL remove it from the list with an undo toast that restores it. When the Advice has saved memories, the detail SHALL instead show one green `已記下 #<id>` card per memory in id order with the stored title, content, tag, and expiry from `/mini/api/memories` (or `這筆記憶已刪除` when it no longer exists) and no link to the context page, SHALL hide the draft card, SHALL omit `記下來` from the bottom bar (`加入待辦` is the primary action), and the last card SHALL offer `再記一筆`, which opens the memo sheet prefilled from the draft (or the summary) with `記下來` that sends it and adds another card.

#### Scenario: Informational memo saved from the phone

- **GIVEN** the detail of a `fyi` Advice with a memo
- **WHEN** the owner taps `記下來`
- **THEN** `POST /mini/api/inbox/advice/:id/memo` is sent and the Advice leaves the list with an undo toast

#### Scenario: Saved memory replaces the draft on the phone

- **GIVEN** an `action` Advice whose memo was saved as memory 233
- **WHEN** the owner opens its detail
- **THEN** a green `已記下 #233` card shows the stored title, content, and tag, and the draft card and `記下來` are gone
- **WHEN** the owner taps `再記一筆`, edits the title, and taps `記下來` in the sheet
- **THEN** a second `已記下` card appears after #233

#### Scenario: Kind label switches the bottom bar

- **WHEN** the owner taps the `知會` label of an open Advice and chooses `待辦`
- **THEN** the kind API is called with `action` and `加入待辦` becomes the primary action

#### Scenario: Tracked Advice on the phone

- **GIVEN** open Advice 301 of kind `track` waiting on `王小明`
- **WHEN** the owner opens the inbox tab
- **THEN** Advice 301 is in the `追蹤中` group and its detail bottom bar offers `催` and `結案`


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
### Requirement: Mini App discussion sheet

The discussion sheet SHALL load the Advice thread, poll it every 3 seconds while open and stop when closed or hidden, send messages through `/mini/api/inbox/advice/:id/messages`, show a thinking indicator while the brain replies, and offer `/reset` from a `/` command menu.

#### Scenario: Polling stops when the sheet closes

- **GIVEN** the discussion sheet is open and polling
- **WHEN** the owner closes it
- **THEN** no further thread request is sent


<!-- @trace
source: mini-app-ui
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/supervisor.go
  - views/css/pages.css
  - views/index.html
  - views/js/core/state.js
  - views/js/data/memory.js
  - views/js/inbox/detail.js
  - views/js/inbox/memo.js
  - views/js/planning/date.js
  - views/js/planning/todo-store.js
  - views/js/schedule/rule.js
  - views/js/shared/advice-memo.js
  - views/js/shared/date.js
  - views/js/shared/draft-diff.js
  - views/js/shared/icons.js
  - views/js/shared/timezone.js
  - views/js/shared/todo-store.js
  - views/js/shell/icons.js
  - views/mini/api.js
  - views/mini/app.js
  - views/mini/calendar.js
  - views/mini/inbox.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/placeholder.js
  - views/mini/sheet.js
  - views/mini/thread.js
  - views/mini/todos.js
tests:
  - contract-tests/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - views/mini_embed_test.go
-->

---
### Requirement: Mini App navigation and refresh

Opening a detail page or sheet SHALL show the Telegram BackButton, which returns to the previous view. Returning the page to the foreground SHALL reload the current tab. Successful complete and save actions SHALL trigger success haptic feedback. A 429 answer SHALL show `操作太頻繁，稍後再試`. The current tab, Advice and studio decision SHALL be kept in the URL hash, never the token. When the page is opened with the query parameter `open`, the Mini App SHALL start at the place it names instead of the default tab: `studio` for the studio tab, `studio/<id>` for that decision; any other value SHALL be ignored.

#### Scenario: Back button closes the detail

- **GIVEN** an Advice detail is open
- **WHEN** the Telegram BackButton is pressed
- **THEN** the inbox list is shown and the BackButton is hidden

#### Scenario: Notice button opens a decision

- **GIVEN** decision `501` waits
- **WHEN** the Mini App is opened with `?open=studio/501`
- **THEN** the studio tab is current and the detail of decision `501` is shown, with the BackButton leading to the list

#### Scenario: Unknown open value

- **WHEN** the Mini App is opened with `?open=settings`
- **THEN** it starts at the default tab

---
### Requirement: Mini App todo sheet shows a parameter table

The Mini App edit-todo sheet SHALL show the note (備註) field directly below the type field with at least 6 visible lines, growing with its content, and below it a collapsible `參數（N）` section (N = number of keys, collapsed by default, expanded automatically when a required connector parameter is empty) holding the same parameter table as the console todo editor (raw keys, connector rows first and fixed, other keys renamable and removable with a trash icon, an `新增參數` button, clearing a value removes the key, kept rows on type change, blank or duplicate keys block saving), laid out for the narrow screen with the key above its value in each row. Saving SHALL send only the changed keys as `params` in the existing `PATCH`. The Mini App gateway SHALL allow reading the connector parameter definitions the table needs, without any connector token or URL.

#### Scenario: Edit a parameter on the phone

- **GIVEN** a todo of type `工作` whose connector defines `assignee`
- **WHEN** the owner opens it in the Mini App, enters `wynne` in `assignee` and saves
- **THEN** the PATCH sends `params` `{"assignee":"wynne"}`

#### Scenario: Remove an extra key on the phone

- **GIVEN** a todo with params `{"ticket_url":"x"}`
- **WHEN** the owner removes the `ticket_url` row in the Mini App and saves
- **THEN** the PATCH sends `params` `{"ticket_url":""}`

#### Scenario: Note comes first and parameters are folded

- **GIVEN** a todo with 3 params and a long note
- **WHEN** the owner opens it in the Mini App
- **THEN** the note field shows below the type with at least 6 lines and the section `參數（3）` is collapsed below it
- **AND** tapping `參數（3）` shows the parameter table

<!-- @trace
source: todo-editor-two-column
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - controllers/inbox/controller.go
  - controllers/todosync/controller.go
  - docs/design/frontend.md
  - routers/miniapp.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/shared/todo-params.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/todos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/todosync/controller_test.go
  - routers/miniapp_test.go
-->

---
### Requirement: Mini App dismisses Advice with a reason

The Advice detail SHALL show a row of two text buttons of equal width, `已處理` and `不需要`, directly above its bottom bar, and the bottom bar SHALL no longer have the single dismiss button. Each SHALL send `POST /mini/api/inbox/advice/:id/dismiss` with the reason `handled` or `not_needed`, and on success leave the detail with the toast `已標為已處理` or `已標為不需要`.

#### Scenario: Mark as not needed on the phone

- **GIVEN** the detail of an open Advice
- **WHEN** the owner taps `不需要`
- **THEN** `POST /mini/api/inbox/advice/:id/dismiss` is sent with `{"reason":"not_needed"}` and the Advice leaves the list with the toast `已標為不需要`

#### Scenario: Bottom bar has both buttons

- **WHEN** the owner opens the detail of an open Advice
- **THEN** a row with `已處理` and `不需要` sits above the bottom bar and the bottom bar has no single dismiss button

<!-- @trace
source: advice-dismiss-reason
updated: 2026-12-15
code:
  - wails-update-1373256744/telebrain-desktop-v0.31.0-windows-amd64.exe
-->

---
### Requirement: Mini App studio tab

The Mini App SHALL have a tab `工作室` after `收件匣` that lists the waiting studio decisions, the one asked first at the top, each with the studio's name, the task title, the question and how long it has waited, and SHALL show their number on the tab while any waits. With none it SHALL show `沒有在等你的決定`. Opening one SHALL show the studio, the task title, the question, every option with its description, a field for the owner's own words, and the task's text and steps folded. Choosing an option SHALL only select it; `送出決定` SHALL send the selected option or, when the field holds text, that text, and SHALL be disabled while there is neither. Selecting an option SHALL clear the field and writing in the field SHALL clear the selection. After a successful answer the Mini App SHALL return to the list without that decision. When a decision was already handled, on opening or on sending, it SHALL show `這項決定已經處理過了` and the current list. When sending fails for another reason the choice and the text SHALL stay. The tab SHALL offer no other studio action.

#### Scenario: Decide with an option

- **GIVEN** decisions `501` and `502` wait
- **WHEN** the owner opens `501`, selects `產品近照` and presses `送出決定`
- **THEN** the answer is sent once, the list shows only `502` and the tab shows `1`

#### Scenario: Decide in own words

- **WHEN** the owner opens `501`, selects `產品近照` and then writes `用店面外觀，但裁成直的`
- **THEN** no option is selected, and `送出決定` sends that text

#### Scenario: Someone answered first

- **GIVEN** the detail of decision `501` is open and it was answered in the control panel
- **WHEN** the owner presses `送出決定`
- **THEN** `這項決定已經處理過了` is shown and the list no longer has `501`

#### Scenario: Selecting is not sending

- **WHEN** the owner taps an option and leaves with the BackButton
- **THEN** no answer is sent and the decision still waits
