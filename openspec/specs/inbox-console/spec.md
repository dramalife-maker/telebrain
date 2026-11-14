# inbox-console Specification

## Purpose

The control panel Inbox tool: listing pending candidates and advice, showing their details, adding candidates to todos, dismissing and restoring items, and keeping the selection in the URL.

## Requirements

### Requirement: Inbox list

The Inbox tool SHALL use the list-detail layout. The list column SHALL show the heading `收件匣`, a line `上次摘要 <time> · 下一次 <time>` in `scheduler.timezone` omitting a part whose time is null, and the groups `待確認 <n>` with the candidates and `建議 <n>` with the advice that are not expired, then an `已過期` group built with a native `details` element that is closed by default and whose summary reads `已過期 <n> · 不計入待處理`. Each row SHALL be a button showing the title and the source on single lines, with `aria-current="true"` when selected. When there is no item at all the detail column SHALL show `都處理完了` and the next digest time. When `GET /api/inbox` returns `enabled: false` the detail column SHALL show `收件匣尚未啟用` with a link to Settings › Inbox Rules.

#### Scenario: Expired items are collapsed

- **GIVEN** one pending candidate and one expired candidate
- **WHEN** the Inbox tool opens
- **THEN** `待確認 1` lists the pending candidate
- **AND** the closed `已過期 1 · 不計入待處理` group holds the expired one

#### Scenario: Nothing left

- **GIVEN** no candidate and no advice
- **WHEN** the Inbox tool opens
- **THEN** the detail column shows `都處理完了`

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

#### Scenario: Placeholders are counted

- **GIVEN** a draft `小工具預計在 [請填入日期] 上線；舊版我可以在 [請填入日期] 前先給你`
- **WHEN** the advice is selected
- **THEN** two fragments are highlighted and the heading shows `有 2 處要你自己填`

#### Scenario: Clipboard denied

- **WHEN** writing to the clipboard is rejected
- **THEN** the status element shows `複製失敗` and `複製草稿` stays enabled

---
### Requirement: Dismiss and restore inbox items

`略過` on a candidate or an advice SHALL send the matching dismiss request, remove the item from the list, select the next item and show the shared undo notice `已略過「<title>」` with `復原` for about 6 seconds. `復原` SHALL send the matching restore request and put the item back. The notice countdown SHALL pause while focus is inside the notice and restart when focus leaves it.

#### Scenario: Undo a dismiss

- **WHEN** the operator dismisses candidate 1 and selects `復原`
- **THEN** the panel sends `POST /api/inbox/candidates/1/restore` and candidate 1 is listed again

#### Scenario: Focus keeps the notice

- **GIVEN** the undo notice is shown
- **WHEN** focus moves to `復原` and stays for 8 seconds
- **THEN** the notice is still shown

---
### Requirement: Selected inbox item in the URL

The panel SHALL record the selected item as `section=candidate-<id>` or `section=advice-<id>` with `view=inbox`. Opening such a URL SHALL select that item, opening the `已過期` group when the item is expired. An unknown section SHALL select the first item. New items from polling SHALL be added without changing the selection.

#### Scenario: Reload keeps the selection

- **GIVEN** advice 20 is selected
- **WHEN** the operator reloads the page
- **THEN** advice 20 is selected
