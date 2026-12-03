## MODIFIED Requirements

### Requirement: Send a discussion message from the panel

`POST /api/inbox/advice/{id}/messages` with `text` of 1 to 4000 characters after trimming SHALL make the bot send `（控制台）<text>` in the home topic as a reply to the latest recorded discussion message with a Telegram id, or to the advice message when there is none, record it as a `user` message from `console`, give the text to the session of that advice, and return HTTP 202 with the message id. The message SHALL NOT be recorded twice. When the bot send fails the response SHALL be HTTP 502 and nothing SHALL be recorded or given to the brain. An unknown advice SHALL return HTTP 404, an advice that is not `sent` HTTP 400, and an unavailable runtime HTTP 503.

#### Scenario: Message from the panel

- **GIVEN** advice 20 whose latest discussion message is 520
- **WHEN** the panel posts `舊版週五可以先給`
- **THEN** the bot sends `（控制台）舊版週五可以先給` replying to 520
- **AND** the session of advice 20 receives the text and its answer replies to the bot message

#### Scenario: Send failure

- **WHEN** the bot send fails
- **THEN** the response is HTTP 502 and the brain receives nothing

### Requirement: Advice thread API

`GET /api/inbox/advice/{id}/thread` SHALL return the discussion messages oldest first with id, role, text, source and time in UTC, the pending proposal or null, the answered questions by index, the current reply draft, and `busy`, which SHALL be true only while the session of that advice is answering. A busy home conversation or a busy session of another advice SHALL NOT make it true. An unknown advice SHALL return HTTP 404.

#### Scenario: Thread after a proposal

- **GIVEN** advice 20 with two recorded messages and a pending proposal
- **WHEN** the panel requests `GET /api/inbox/advice/20/thread`
- **THEN** the response lists both messages in order and includes the proposal

#### Scenario: Busy belongs to one advice

- **GIVEN** the session of advice `#12` is answering
- **WHEN** the panel requests the threads of `#12` and `#15`
- **THEN** `#12` reports `busy` true and `#15` reports `busy` false

## REMOVED Requirements

### Requirement: Read-only project access during advice discussion turns

**Reason**: The owner decided on 2026-12-03 that advice discussion turns get the permissions of the home conversation, in their own advice session.

**Migration**: Advice discussion permissions are defined by `advice-discussion-session` "Advice sessions have the permissions of the home conversation"; the prompt no longer lists readable projects.
