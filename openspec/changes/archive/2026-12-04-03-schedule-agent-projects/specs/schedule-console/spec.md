## MODIFIED Requirements

### Requirement: Read-first schedule fields

The detail SHALL list the fields 標題, 類型, 執行方式, 重複, 聊天, 話題 and Prompt, and for schedules whose `kind` is `agent` also Agent and 模型, each first showing its name and current value with an edit control. Editing SHALL open the input in place; confirming SHALL keep the value as an unsaved edit marked `未儲存`, and cancelling SHALL restore the value held before editing. 類型 SHALL be a button group of `個人` and `工作` for `personal` and `work`. 執行方式 SHALL be a button group of `提醒` and `Agent` for `static` and `agent`; switching to `Agent` SHALL show Agent and 模型 with the brain agent and the follow option, and switching to `提醒` SHALL hide them. The detail SHALL NOT show a 專案 field. 重複 SHALL show the plain-language rule and edit it with the rule editor of the new schedule card, showing the next run returned by `POST /api/schedules/preview` or the preview error, which SHALL block saving. 重複 SHALL NOT be editable for a done schedule. 聊天 SHALL be a button group of the allowed chats from settings, labelled by their label or chat id, plus the schedule's current chat when it is not allowed. 話題 SHALL be a text input where blank means the main topic. Prompt longer than 80 characters SHALL be collapsed with `展開全文`. While there are unsaved edits the detail SHALL show `<n> 項未儲存。儲存後下次執行就會套用，不需重啟。` with `捨棄` and `儲存`. Saving SHALL send one `PUT /api/schedules/{id}` with `title`, `prompt`, `sphere`, `chat_id`, `message_thread_id` (null when blank), `cron` and `is_recurring` when 重複 was edited, and, when 執行方式 is `Agent`, `agent` with `agent_type` and `agent_model`. A blank title, prompt or chat SHALL open that field with an error and SHALL NOT send the request. A failed save SHALL keep every edit and show the returned error in a red block. Discard SHALL restore every field. Selecting another schedule or filter while edits are unsaved SHALL ask for confirmation through the shared confirmation dialog.

#### Scenario: Edit and save the title

- **GIVEN** schedule 1 titled `晨報`
- **WHEN** the operator edits the title to `早安晨報`, confirms and saves
- **THEN** the panel sends `PUT /api/schedules/1` with `title` `早安晨報`
- **AND** the save bar disappears and the title reads `早安晨報`

#### Scenario: Save failure keeps edits

- **GIVEN** an unsaved title edit
- **WHEN** the save request fails with error `chat_id 不在允許清單`
- **THEN** the edit and the save bar remain
- **AND** the error is shown in a red block

#### Scenario: Blank prompt

- **WHEN** the operator clears the prompt, confirms and saves
- **THEN** no request is sent and the prompt field is open with an error

#### Scenario: Switching with unsaved edits

- **GIVEN** an unsaved edit on schedule 1
- **WHEN** the operator selects schedule 2 and cancels the confirmation
- **THEN** schedule 1 stays selected with its edit

#### Scenario: Change the rule

- **GIVEN** schedule 1 with rule `0 9 * * 1`
- **WHEN** the operator edits 重複 to 每天 07:00 and saves
- **THEN** the panel sends `PUT /api/schedules/1` with `cron` `0 7 * * *` and `is_recurring` true
- **AND** 下次執行 shows the new next run

#### Scenario: Switch to a reminder

- **GIVEN** an agent schedule
- **WHEN** the operator switches 執行方式 to `提醒` and saves
- **THEN** the request has no `agent` field
- **AND** Agent and 模型 are no longer shown

### Requirement: Create the confirmed schedule

`建立排程` SHALL send `POST /api/schedules` with the edited fields, the draft's `sphere` and `message_thread_id`, and a null `agent_model`, with no agent type for `提醒` and never a project. On success the card SHALL close, the Schedule tool SHALL select the new schedule with the `全部` filter, and the panel SHALL announce `已建立` in a `role="status"` region. On failure the card SHALL show the error in a red block and keep every field.

#### Scenario: Create

- **WHEN** the operator confirms a draft and the server returns HTTP 201 with schedule 21
- **THEN** the card closes and schedule 21 is selected

#### Scenario: Create fails

- **WHEN** the server returns HTTP 400 with `error`
- **THEN** the card shows the error and every edited field keeps its value

