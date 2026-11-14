## ADDED Requirements

### Requirement: Shared schedule creation validation

MCP `schedule_add` and `POST /api/schedules` SHALL validate a new schedule with the same rules and error texts: required title, prompt, cron and chat id; `kind` of `static` or `agent`; `sphere` of `personal` or `work`; no agent type, model or project for `static`; an enabled catalog agent for `agent`; a known project name; a parseable rule whose first run is in the future. `POST /api/schedules` SHALL additionally require `chat_id` to be an allowed chat, SHALL use the request's `message_thread_id` as given, and SHALL return HTTP 201 with the created schedule in the shape of `GET /api/schedules/{id}`, or HTTP 400 with `error`.

#### Scenario: Create from the panel

- **WHEN** the panel posts a valid static schedule for an allowed chat
- **THEN** the response is HTTP 201 and `GET /api/schedules/<id>` returns it

#### Scenario: Chat outside the allowlist

- **WHEN** the panel posts a schedule whose `chat_id` is not in `chat.allowed`
- **THEN** the response is HTTP 400 and no schedule is created

#### Scenario: Expired one-time schedule

- **WHEN** the panel posts a one-time schedule whose time has passed
- **THEN** the response is HTTP 400 with the same error text `schedule_add` returns

---
### Requirement: Schedule rule preview

`POST /api/schedules/preview` with `cron` and `is_recurring` SHALL return `{ ok: true, next_run }` with the next run in UTC, without calling any agent, or HTTP 400 with `error` when the rule cannot be parsed or a one-time time has passed.

#### Scenario: Weekly rule

- **WHEN** the panel previews `0 9 * * 1` with `is_recurring` true
- **THEN** `next_run` is the next Monday 09:00 in `scheduler.timezone`, expressed in UTC

#### Scenario: Invalid rule

- **WHEN** the panel previews `61 9 * * *`
- **THEN** the response is HTTP 400 with `error`

---
### Requirement: Schedule draft from a sentence

`POST /api/schedules/draft` with a non-empty `sentence` SHALL open a new session of the configured brain agent and model that has no MCP tools and denies every permission request, ask it to return one schedule as JSON, close the session, and SHALL NOT write any schedule or touch the brain's conversation session. The request context given to the agent SHALL include the current local time and `scheduler.timezone`, the allowed chats with their labels, the home chat, the enabled agents and the enabled projects. The draft SHALL use the home chat and home topic when the sentence names no chat, the brain agent when an agent schedule names no agent, `personal` when the sphere is unclear, and a null `agent_model`. The draft SHALL pass the shared creation validation, and the response SHALL include its `next_run`. The response SHALL be HTTP 400 for an empty sentence, 409 while another draft is running, 422 with `error` when the agent declines or its output is not a valid schedule, 502 when the agent run fails, 503 when the drafter is unavailable and 504 after 120 seconds. When the client aborts the request the session SHALL be closed.

#### Scenario: Weekly reminder

- **GIVEN** the drafter returns `{"title":"寫週報","kind":"static","prompt":"記得寫週報","is_recurring":true,"cron":"0 9 * * 1","sphere":"work","chat_id":"<home chat>","agent_type":null,"project":null}`
- **WHEN** the panel posts `每週一早上 9 點提醒我寫週報`
- **THEN** the response is HTTP 200 with that draft and its `next_run`
- **AND** no schedule is created

#### Scenario: Agent declines

- **GIVEN** the drafter returns `{"error":"看不出時間"}`
- **WHEN** the panel posts a sentence
- **THEN** the response is HTTP 422 with `error` containing `看不出時間`

#### Scenario: Draft outside the allowlist

- **GIVEN** the drafter returns a draft whose `chat_id` is not allowed
- **WHEN** the panel posts a sentence
- **THEN** the response is HTTP 422

#### Scenario: Second draft while one is running

- **GIVEN** a draft request is in progress
- **WHEN** the panel posts another sentence
- **THEN** the response is HTTP 409
