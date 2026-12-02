## MODIFIED Requirements

### Requirement: Selected schedule in the URL

The panel SHALL record the selected schedule as `section=<id>` with `view=schedule`, and the followup and external sync sections of the Automation tool as `section=followups` and `section=sync`. Opening `/?view=schedule` without a section SHALL show the schedule section. Opening `/?view=schedule&section=<id>` SHALL select that schedule with the `全部` filter. A missing or unknown id SHALL select the first listed schedule, or show an empty detail when there is none. Selecting a schedule in the Overview or Calendar tool SHALL switch to the Automation tool's schedule section with that schedule selected and the `全部` filter.

#### Scenario: Reload keeps the selection

- **GIVEN** schedule 7 is selected
- **WHEN** the operator reloads the page
- **THEN** schedule 7 is selected

#### Scenario: Open from the overview

- **WHEN** the operator selects schedule 3 in the Overview tool
- **THEN** the Automation tool is active with schedule 3 selected
- **AND** the URL contains `view=schedule&section=3`

#### Scenario: Reload keeps the section

- **GIVEN** the operator opened the external sync section
- **WHEN** the operator reloads the page
- **THEN** the URL contains `view=schedule&section=sync` and the external sync section is shown

### Requirement: New schedule card

While the schedule section of the Automation tool is shown the panel SHALL show a `＋ 新增排程` control at the bottom-right above the runtime label, and SHALL NOT show it on other tools or on the followup and external sync sections. Selecting it SHALL open a `role="dialog"` card titled `新增排程` with a sentence input that receives focus. Escape or `取消` SHALL close the card, and Ctrl+Enter SHALL act as `交給大腦整理`, which SHALL be disabled while the input is blank. Submitting SHALL send `POST /api/schedules/draft` and show `大腦正在整理「<sentence>」… 可以先去處理其他項目。` with only `取消`; switching tools SHALL NOT abort the request; `取消` SHALL abort it and close the card. A failed draft SHALL show the error in a red block and keep the sentence.

#### Scenario: Only on the schedule section

- **WHEN** the Overview tool is active
- **THEN** `＋ 新增排程` is not visible

#### Scenario: Hidden on the other sections

- **WHEN** the operator opens the followup section of the Automation tool
- **THEN** `＋ 新增排程` is not visible

#### Scenario: Cancel while waiting

- **GIVEN** a draft request is pending
- **WHEN** the operator selects `取消`
- **THEN** the request is aborted and the card closes

#### Scenario: Draft fails

- **WHEN** the draft request returns HTTP 422 with `error` `看不出時間`
- **THEN** the card shows `看不出時間` in a red block and the sentence is kept
