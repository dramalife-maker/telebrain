## ADDED Requirements

### Requirement: Reset an advice discussion session from the panel

`POST /api/inbox/advice/{id}/session/reset` SHALL delete the stored discussion session of that advice so the next discussion message starts a new agent session, and SHALL return HTTP 200 whether or not a session was stored. It SHALL return HTTP 409 and keep the session while that advice's session is answering, HTTP 404 for an unknown advice, and HTTP 503 when the runtime is unavailable. It SHALL NOT change the discussion messages, the advice content, the answered questions or the pending proposal. When the operator submits `/reset` in the advice discussion input of the panel, ignoring surrounding spaces and letter case, the panel SHALL call this API instead of sending a discussion message, SHALL NOT send anything to Telegram or the brain, and on success SHALL show the notice `已重開討論 session，下一則訊息會開新的對話；建議內容與已回答問題仍會帶給助理` without recording it in the discussion. When the discussion input starts with `/`, the panel SHALL show above the input a command menu titled `指令` listing the available commands, each with its name and a one-line description (`/reset` — `重開這則建議的討論 session`), filtered by the typed prefix; arrow keys SHALL move the highlight, Enter or Tab SHALL fill in the highlighted command, Escape or a non-matching input SHALL close the menu, and selecting with the mouse SHALL fill in the command.

#### Scenario: Reset then talk

- **GIVEN** advice 184 has a stored discussion session `S1`
- **WHEN** the operator submits `/reset` in its discussion input and then sends `更新摘要`
- **THEN** no message is sent to Telegram for `/reset`, the notice is shown, and `更新摘要` is answered in a new session other than `S1`

#### Scenario: Reset while answering

- **GIVEN** the session of advice 184 is answering
- **WHEN** the panel requests `POST /api/inbox/advice/184/session/reset`
- **THEN** the response is HTTP 409 and the stored session is kept

#### Scenario: Reset keeps the thread

- **GIVEN** advice 184 with two discussion messages and a pending proposal
- **WHEN** its session is reset
- **THEN** `GET /api/inbox/advice/184/thread` still lists both messages and the proposal

#### Scenario: Command menu

- **WHEN** the operator types `/` in the discussion input of advice 184
- **THEN** a menu titled `指令` lists `/reset` with `重開這則建議的討論 session`
- **AND** typing `/x` closes the menu and pressing Enter on the highlighted `/reset` fills it into the input
