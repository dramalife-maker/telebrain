## ADDED Requirements

### Requirement: New schedule card

While the Schedule tool is active the panel SHALL show a `＋ 新增排程` control at the bottom-right above the runtime label, and SHALL NOT show it on other tools. Selecting it SHALL open a `role="dialog"` card titled `新增排程` with a sentence input that receives focus. Escape or `取消` SHALL close the card, and Ctrl+Enter SHALL act as `交給大腦整理`, which SHALL be disabled while the input is blank. Submitting SHALL send `POST /api/schedules/draft` and show `大腦正在整理「<sentence>」… 可以先去處理其他項目。` with only `取消`; switching tools SHALL NOT abort the request; `取消` SHALL abort it and close the card. A failed draft SHALL show the error in a red block and keep the sentence.

#### Scenario: Only on the Schedule tool

- **WHEN** the Overview tool is active
- **THEN** `＋ 新增排程` is not visible

#### Scenario: Cancel while waiting

- **GIVEN** a draft request is pending
- **WHEN** the operator selects `取消`
- **THEN** the request is aborted and the card closes

#### Scenario: Draft fails

- **WHEN** the draft request returns HTTP 422 with `error` `看不出時間`
- **THEN** the card shows `看不出時間` in a red block and the sentence is kept

---
### Requirement: Editable schedule confirmation

After a successful draft the card SHALL show `確認這個排程` with editable fields: 標題; 執行方式 as a button group `提醒` and `Agent` for `static` and `agent`; Agent as a select of enabled agents when 執行方式 is Agent; 重複 as a rule editor; 下次執行 read-only; 傳到 as a button group of allowed chats; and the content labelled `送出文字` for `提醒` or `交給 Agent 的指令` for `Agent`. The rule editor SHALL offer 一次 with date and time, 每天, 週一至五, 每週幾 with weekday checkboxes, and 每月幾日 with a day of month, each with one or more times; several times SHALL share the same minute or show `多個時間的分鐘必須相同`. A drafted rule outside these shapes SHALL open an advanced cron text field. After a rule change the panel SHALL call `POST /api/schedules/preview` and update 下次執行, or show the error below the rule and disable `建立排程`. `重新描述` SHALL return to the sentence input with the sentence kept.

#### Scenario: Change the time

- **GIVEN** a draft with rule `0 9 * * 1`
- **WHEN** the operator changes the time to `10:30`
- **THEN** the panel previews `30 10 * * 1` and 下次執行 shows the returned time

#### Scenario: Mixed minutes

- **WHEN** the operator sets the times `09:00` and `18:30` for 每天
- **THEN** the rule shows `多個時間的分鐘必須相同` and `建立排程` is disabled

#### Scenario: Unsupported drafted rule

- **GIVEN** a draft with rule `*/15 * * * *`
- **WHEN** the confirmation is shown
- **THEN** the rule is an advanced cron text field holding `*/15 * * * *`

##### Example: rule editor mapping

| 重複 | Fields | `cron` | `is_recurring` |
| ---- | ------ | ------ | -------------- |
| 一次 | 2026-11-20, 09:00 | `2026-11-20 09:00` | false |
| 每天 | 07:00 | `0 7 * * *` | true |
| 週一至五 | 07:00 | `0 7 * * 1-5` | true |
| 每週幾 | 一、三、五, 09:30 | `30 9 * * 1,3,5` | true |
| 每月幾日 | 1, 08:00 | `0 8 1 * *` | true |
| 每天 | 09:00, 18:00 | `0 9,18 * * *` | true |

---
### Requirement: Create the confirmed schedule

`建立排程` SHALL send `POST /api/schedules` with the edited fields, the draft's `sphere`, `message_thread_id` and `project`, and a null `agent_model`, and with no agent type or project for `提醒`. On success the card SHALL close, the Schedule tool SHALL select the new schedule with the `全部` filter, and the panel SHALL announce `已建立` in a `role="status"` region. On failure the card SHALL show the error in a red block and keep every field.

#### Scenario: Create

- **WHEN** the operator confirms a draft and the server returns HTTP 201 with schedule 21
- **THEN** the card closes and schedule 21 is selected

#### Scenario: Create fails

- **WHEN** the server returns HTTP 400 with `error`
- **THEN** the card shows the error and every edited field keeps its value
