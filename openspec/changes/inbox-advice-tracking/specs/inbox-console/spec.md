## MODIFIED Requirements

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
