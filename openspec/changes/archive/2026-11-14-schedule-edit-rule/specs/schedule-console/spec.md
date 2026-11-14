## MODIFIED Requirements

### Requirement: Read-first schedule fields

The detail SHALL list the fields 標題, 類型, 執行方式, 重複, 聊天, 話題 and Prompt, and for schedules whose `kind` is `agent` also Agent, 模型 and 專案, each first showing its name and current value with an edit control. Editing SHALL open the input in place; confirming SHALL keep the value as an unsaved edit marked `未儲存`, and cancelling SHALL restore the value held before editing. 類型 SHALL be a button group of `個人` and `工作` for `personal` and `work`. 執行方式 SHALL be a button group of `提醒` and `Agent` for `static` and `agent`; switching to `Agent` SHALL show Agent, 模型 and 專案 with the brain agent, the follow option and `（無）`, and switching to `提醒` SHALL hide them. 重複 SHALL show the plain-language rule and edit it with the rule editor of the new schedule card, showing the next run returned by `POST /api/schedules/preview` or the preview error, which SHALL block saving. 重複 SHALL NOT be editable for a done schedule. 聊天 SHALL be a button group of the allowed chats from settings, labelled by their label or chat id, plus the schedule's current chat when it is not allowed. 話題 SHALL be a text input where blank means the main topic. Prompt longer than 80 characters SHALL be collapsed with `展開全文`. 專案 SHALL be a select whose first option `（無）` means no project. While there are unsaved edits the detail SHALL show `<n> 項未儲存。儲存後下次執行就會套用，不需重啟。` with `捨棄` and `儲存`. Saving SHALL send one `PUT /api/schedules/{id}` with `title`, `prompt`, `sphere`, `chat_id`, `message_thread_id` (null when blank), `cron` and `is_recurring` when 重複 was edited, and, when 執行方式 is `Agent`, `agent` with `agent_type`, `agent_model` and `project_id`. A blank title, prompt or chat SHALL open that field with an error and SHALL NOT send the request. A failed save SHALL keep every edit and show the returned error in a red block. Discard SHALL restore every field. Selecting another schedule or filter while edits are unsaved SHALL ask for confirmation through the shared confirmation dialog.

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
- **AND** Agent, 模型 and 專案 are no longer shown

### Requirement: Pause, resume and delete from the schedule detail

The detail SHALL show `暫停` for a schedule that is not paused and `恢復` for a paused one, neither for a done schedule, and a `刪除…` control with a danger outline. Pause and resume SHALL send `POST /api/schedules/{id}/pause` or `/resume`, reload the list keeping the selection and announce `已暫停` or `已恢復` in a `role="status"` region. A failed pause or resume SHALL show the error in a red block, and when the error is `這個一次性排程的時間已過，請先修改時間` the block SHALL append `請先在「重複」修改時間。`. `刪除…` SHALL open the shared confirmation dialog titled `刪除排程「<title>」？` with the body `刪除後不會再執行，也無法復原。只想暫時停掉的話，可以改用「暫停」。`, offering `改為暫停` when the schedule is neither paused nor done. Confirming SHALL send `DELETE /api/schedules/{id}`, remove the schedule from the list, select the next schedule, else the previous one, else show an empty detail, and announce `已刪除`. A 404 response SHALL be treated as already deleted.

#### Scenario: Pause a schedule

- **WHEN** the operator selects `暫停` on an active schedule
- **THEN** the panel sends `POST /api/schedules/<id>/pause`
- **AND** the control reads `恢復` and its state reads `已暫停`

#### Scenario: Expired one-time resume

- **GIVEN** a paused one-time schedule whose time has passed
- **WHEN** the operator selects `恢復`
- **THEN** the detail shows `這個一次性排程的時間已過，請先修改時間 可以在 Telegram 請大腦修改時間。` in a red block
- **AND** the control still reads `恢復`

#### Scenario: Pause instead of delete

- **WHEN** the operator opens `刪除…` on an active schedule and selects `改為暫停`
- **THEN** the panel sends the pause request and no delete request

#### Scenario: Delete a schedule

- **WHEN** the operator confirms deleting schedule 5
- **THEN** the panel sends `DELETE /api/schedules/5`
- **AND** schedule 5 is no longer listed

#### Scenario: Fix an expired one-time schedule

- **GIVEN** a paused one-time schedule whose time has passed
- **WHEN** the operator edits 重複 to a future time, saves and selects `恢復`
- **THEN** the resume request succeeds and the control reads `暫停`
