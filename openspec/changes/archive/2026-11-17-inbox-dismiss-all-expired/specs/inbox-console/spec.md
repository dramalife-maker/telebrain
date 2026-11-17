## MODIFIED Requirements

### Requirement: Inbox list

The Inbox tool SHALL use the list-detail layout. The list column SHALL show the heading `收件匣`, a line `上次摘要 <time> · 下一次 <time>` in `scheduler.timezone` omitting a part whose time is null, and the groups `待確認 <n>` with the candidates and `建議 <n>` with the advice that are not expired, then an `已過期` group built with a native `details` element that is closed by default and whose summary reads `已過期 <n> · 不計入待處理`. When the `已過期` group is open it SHALL show a `全部略過` button above its rows, outside the `summary` element. Each row SHALL be a button showing the title and the source on single lines, with `aria-current="true"` when selected. When there is no item at all the detail column SHALL show `都處理完了` and the next digest time. When `GET /api/inbox` returns `enabled: false` the detail column SHALL show `收件匣尚未啟用` with a link to Settings › Inbox Rules.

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

## ADDED Requirements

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