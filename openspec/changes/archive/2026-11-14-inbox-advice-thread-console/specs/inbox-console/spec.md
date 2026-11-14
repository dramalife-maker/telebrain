## ADDED Requirements

### Requirement: Advice discussion panel

The advice detail SHALL show a discussion panel titled `和大腦討論 #<id>` with the message count and the note `與 Telegram 的「建議 #<id>」同一串，兩邊同步`. The message area SHALL have a fixed height, scroll internally, start at the newest message, and group messages under date separators reading `今天`, `昨天` or `M/D` in `scheduler.timezone`. User messages SHALL appear on one side and brain messages on the other, each with its time and `Telegram` or `控制台`, inserted as text. With no messages the panel SHALL show the empty-state note. While the panel is open the panel SHALL refresh the thread with the shell poll; when new messages arrive and the area was at the bottom it SHALL stay at the bottom, otherwise it SHALL keep its position and show `有新訊息`, which scrolls to the bottom. Candidates SHALL NOT show the panel. At narrow widths the panel SHALL wrap below the detail.

#### Scenario: Messages grouped by date

- **GIVEN** a thread with a message from yesterday and two from today
- **WHEN** the advice is selected
- **THEN** the panel shows `昨天` above the first message and `今天` above the other two

#### Scenario: Reading history keeps its place

- **GIVEN** the operator scrolled up in the message area
- **WHEN** a new brain message arrives from polling
- **THEN** the scroll position is unchanged and `有新訊息` is shown

---
### Requirement: Send a message from the discussion panel

The panel SHALL offer a labelled multi-line input `回覆建議 #<id>` with a `送出` button. Enter without Shift SHALL send and Shift+Enter SHALL insert a line break; Enter SHALL NOT send while an input method is composing, detected by `isComposing` or key code 229. Blank input SHALL NOT be sent. Sending SHALL post `POST /api/inbox/advice/{id}/messages`, clear the input on HTTP 202 and show `大腦思考中，可以先去處理其他項目` until a newer brain message appears or the thread is no longer busy. A failed send SHALL show the error in the panel and keep the input.

#### Scenario: Enter while composing

- **GIVEN** the operator is composing Chinese text with an input method
- **WHEN** Enter is pressed to confirm a candidate
- **THEN** no message is sent and the input keeps its text

#### Scenario: Send and wait

- **WHEN** the operator sends `舊版週五可以先給`
- **THEN** the panel posts it, clears the input and shows the thinking note
- **AND** the note disappears when the brain answer arrives

---
### Requirement: Adopt a proposed draft

When the thread has a pending proposal, the advice detail SHALL show above the reply draft a block titled `大腦提議的新草稿 · 綠色是改動處` with the proposed draft, highlighting in green the text inserted or replaced relative to the current draft, and the controls `採用新草稿` and `保留原本`. When the two drafts together exceed 4000 characters the block SHALL show the proposed draft without highlights and note `內容較長，未標示改動處`. `採用新草稿` SHALL call adopt, replace the shown reply draft and remove the block; `保留原本` SHALL call discard and remove the block. A failure SHALL show the error in the block.

#### Scenario: Adopt

- **GIVEN** the draft `舊版可以在 [請填入日期] 前先給你` and the proposal `舊版可以在 11/13 前先給你`
- **WHEN** the advice is selected
- **THEN** `11/13` is highlighted in the proposal block
- **AND** selecting `採用新草稿` makes the reply draft `舊版可以在 11/13 前先給你`

---
### Requirement: Answered questions

Each open question whose index has an answer in the thread SHALL show `✓ 已回答` after it and the answer below it.

#### Scenario: One answered question

- **GIVEN** three questions and an answer for index 1
- **WHEN** the advice is selected
- **THEN** only the second question shows `✓ 已回答` with its answer
