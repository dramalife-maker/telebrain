## MODIFIED Requirements

### Requirement: Inbox list

The Inbox tool SHALL use the list-detail layout. The list column SHALL show the heading `收件匣`, then the digest times in `scheduler.timezone` on two lines, `上次摘要 <time>` on the first and `下一次 <time>` on the second, omitting a line whose time is null, and the groups `待確認 <n>` with the candidates and `建議 <n>` with the advice that are not expired and not added to todos, then `已轉待辦 <n>` with the open advice that were added to todos, each row showing `#<todo id>` and not counted as pending, then an `已過期` group built with a native `details` element that is closed by default and whose summary reads `已過期 <n> · 不計入待處理`. When the `已過期` group is open it SHALL show a `全部略過` button above its rows, outside the `summary` element. Each row SHALL be a button showing the title and the source on single lines, with `aria-current="true"` when selected. When there is no item at all the detail column SHALL show `都處理完了` and the next digest time. When `GET /api/inbox` returns `enabled: false` the detail column SHALL show `收件匣尚未啟用` with a link to Settings › Inbox Rules.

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



---

#### Scenario: Advice added to todos moves to its own group

- **GIVEN** open advice 197 with `todo_ref` `58` and open advice 198 without a todo
- **WHEN** the Inbox tool opens
- **THEN** advice 198 is under `建議 1` and advice 197 is under `已轉待辦 1` showing `#58`


