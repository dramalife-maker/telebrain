## MODIFIED Requirements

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
