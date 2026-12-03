## MODIFIED Requirements

### Requirement: Send a message from the discussion panel

The panel SHALL offer a labelled multi-line input `回覆建議 #<id>` with a `送出` button. Enter without Shift SHALL send and Shift+Enter SHALL insert a line break; Enter SHALL NOT send while an input method is composing, detected by `isComposing` or key code 229. Blank input SHALL NOT be sent. Sending SHALL post `POST /api/inbox/advice/{id}/messages`, clear the input on HTTP 202 and show `大腦思考中，可以先去處理其他項目` in the discussion of that advice until a newer brain message appears or its thread is no longer busy. The note SHALL NOT be shown in the discussion of another advice. A failed send SHALL show the error in the panel and keep the input.

#### Scenario: Enter while composing

- **GIVEN** the operator is composing Chinese text with an input method
- **WHEN** Enter is pressed to confirm a candidate
- **THEN** no message is sent and the input keeps its text

#### Scenario: Send and wait

- **WHEN** the operator sends `舊版週五可以先給`
- **THEN** the panel posts it, clears the input and shows the thinking note
- **AND** the note disappears when the brain answer arrives

#### Scenario: Note stays with its advice

- **GIVEN** the operator sent a message in `#12` and the brain is still answering it
- **WHEN** the operator opens `#15`
- **THEN** the discussion of `#15` shows no thinking note
- **AND** opening `#12` again shows the note
