## MODIFIED Requirements

### Requirement: Schedule record fields and validation

A schedule SHALL be stored with the fields `id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, message_thread_id, sphere, agent_type, agent_model, created_at`. A schedule SHALL NOT have a project field. `kind` SHALL be either `static` or `agent`. `sphere` SHALL be either `personal` or `work`. When `kind` is `static`, `agent_type` and `agent_model` SHALL be `NULL`. When `kind` is `agent`, `agent_type` SHALL be non-`NULL` and SHALL match an entry key in the currently loaded agent catalog (`config.agents`).

#### Scenario: Creating a static schedule with an agent-only field set

- **WHEN** a caller creates a schedule with `kind=static` and a non-null `agent_type`
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with an unknown agent_type

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` that does not exist in the loaded agent catalog
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with a valid catalog key

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` matching a catalog entry
- **THEN** the system SHALL accept the creation

#### Scenario: Schedules carry no project

- **WHEN** a caller reads a schedule through `GET /api/schedules/{id}` or MCP `schedule_list`
- **THEN** the result has no project field

### Requirement: Shared schedule creation validation

MCP `schedule_add` and `POST /api/schedules` SHALL validate a new schedule with the same rules and error texts: required title, prompt, cron and chat id; `kind` of `static` or `agent`; `sphere` of `personal` or `work`; no agent type or model for `static`; an enabled catalog agent for `agent`; a parseable rule whose first run is in the future. Neither SHALL accept a project. `POST /api/schedules` SHALL additionally require `chat_id` to be an allowed chat, SHALL use the request's `message_thread_id` as given, and SHALL return HTTP 201 with the created schedule in the shape of `GET /api/schedules/{id}`, or HTTP 400 with `error`.

#### Scenario: Create from the panel

- **WHEN** the panel posts a valid static schedule for an allowed chat
- **THEN** the response is HTTP 201 and `GET /api/schedules/<id>` returns it

#### Scenario: Chat outside the allowlist

- **WHEN** the panel posts a schedule whose `chat_id` is not in `chat.allowed`
- **THEN** the response is HTTP 400 and no schedule is created

#### Scenario: Expired one-time schedule

- **WHEN** the panel posts a one-time schedule whose time has passed
- **THEN** the response is HTTP 400 with the same error text `schedule_add` returns

### Requirement: Schedule draft from a sentence

`POST /api/schedules/draft` with a non-empty `sentence` SHALL open a new session of the configured brain agent and model that has no MCP tools and denies every permission request, ask it to return one schedule as JSON, close the session, and SHALL NOT write any schedule or touch the brain's conversation session. The request context given to the agent SHALL include the current local time and `scheduler.timezone`, the allowed chats with their labels, the home chat and the enabled agents, and SHALL NOT include projects. The draft SHALL use the home chat and home topic when the sentence names no chat, the brain agent when an agent schedule names no agent, `personal` when the sphere is unclear, and a null `agent_model`, and SHALL NOT contain a project. The draft SHALL pass the shared creation validation, and the response SHALL include its `next_run`. The response SHALL be HTTP 400 for an empty sentence, 409 while another draft is running, 422 with `error` when the agent declines or its output is not a valid schedule, 502 when the agent run fails, 503 when the drafter is unavailable and 504 after 120 seconds. When the client aborts the request the session SHALL be closed.

#### Scenario: Weekly reminder

- **GIVEN** the drafter returns `{"title":"寫週報","kind":"static","prompt":"記得寫週報","is_recurring":true,"cron":"0 9 * * 1","sphere":"work","chat_id":"<home chat>","agent_type":null}`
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

### Requirement: Panel edits the schedule rule and kind

`PUT /api/schedules/{id}` SHALL accept optional `cron` and `is_recurring`, which SHALL be sent together. When they are present the system SHALL validate the rule with the same rules and error texts as MCP `schedule_edit`, SHALL set `next_run` to the next occurrence after the current time, SHALL reject a rule whose first run has passed with HTTP 400, and SHALL keep `paused_at` unchanged. A request with an `agent` field SHALL set `kind` to `agent`; a request without it SHALL set `kind` to `static` and clear `agent_type` and `agent_model`. Editing a done schedule SHALL fail with HTTP 400.

#### Scenario: Change a weekly rule to daily

- **GIVEN** active schedule 1 with `cron` `0 9 * * 1`
- **WHEN** the panel sends `PUT /api/schedules/1` with `cron` `0 7 * * *` and `is_recurring` true
- **THEN** `GET /api/schedules/1` returns `cron` `0 7 * * *` and `next_run` is the next 07:00 in `scheduler.timezone`, expressed in UTC

#### Scenario: Rule without is_recurring

- **WHEN** the panel sends `cron` without `is_recurring`
- **THEN** the response is HTTP 400 and the schedule is unchanged

#### Scenario: Paused schedule keeps paused

- **GIVEN** a paused schedule
- **WHEN** the panel changes its rule
- **THEN** `paused_at` is unchanged

#### Scenario: Agent schedule becomes a reminder

- **GIVEN** an agent schedule
- **WHEN** the panel sends `PUT` without `agent`
- **THEN** `kind` is `static` and `agent_type` and `agent_model` are null

### Requirement: Agent schedule triggers execute via the catalog agent

When a schedule with `kind=agent` triggers, the system SHALL look up the agent catalog entry keyed by `agent_type`, SHALL launch it with its provider's kind, effective command, effective args and environment variables, and SHALL override the entry's `model` with `agent_model` when `agent_model` is non-`NULL`. The session SHALL use the agent's home as its working directory and SHALL be given the agent's accessible projects with the same opening prompt as a conversation session of that agent. Because no interactive user is available at trigger time, the session SHALL use the unattended permission rule: reads SHALL be allowed; file-editing requests SHALL be allowed only when every target path, after normalization and link resolution, lies inside the agent home or an accessible enabled writable project, and refused with an audit entry otherwise; file-editing requests that target anything under a `.claude`, `.agents` or `.cursor` folder at any depth inside the home, or the file `<home>\.mcp.json`, SHALL be refused with an audit entry even though they lie inside the home, so skills, hook scripts and agent configuration can only be changed from the console or a conversation session; the memory file under `<home>\.brain\` stays writable; shell execution SHALL be allowed only when the agent has at least one accessible enabled writable project, and refused otherwise; MCP tools SHALL be allowed, including the owner's own MCP servers, `Skill` and `ToolSearch`, except telebrain tools reserved for followup runs (such as `followup_complete`), which SHALL be refused in schedule sessions; `AskUserQuestion`, `EnterPlanMode` and `ExitPlanMode` SHALL be refused; other built-in tools whose permission request carries no tool kind SHALL be refused. For Claude ACP the session SHALL be opened with `_meta` `permissions.ask` `["*"]`; codex, cursor and agy SHALL be opened as before. When opening the agent ACP session for that trigger, the system SHALL pass the telebrain built-in MCP server in `mcp_servers` (hybrid attach). The resulting output SHALL be sent to the schedule's `chat_id`/`message_thread_id`. When the agent's home cannot be used, the trigger SHALL fail and be reported to the schedule's chat as other trigger failures are.

#### Scenario: An agent schedule fires with an explicit model override

- **WHEN** an `agent` schedule with a non-null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` through its provider using `agent_model` in place of the catalog entry's configured model, and SHALL send the execution result to the schedule's `chat_id`/`message_thread_id`

#### Scenario: An agent schedule fires with no model override

- **WHEN** an `agent` schedule with a null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` using that catalog entry's configured default model

#### Scenario: Agent schedule session receives telebrain MCP

- **WHEN** an `agent` schedule triggers
- **THEN** the ACP session open for that trigger includes the telebrain built-in MCP server in `mcp_servers`

#### Scenario: Agent schedule runs in the agent home

- **GIVEN** agent `crm-devops` whose home is `E:\work\crm-tools` and whose accessible projects include `crm`
- **WHEN** an agent schedule of `crm-devops` triggers
- **THEN** the session's working directory is `E:\work\crm-tools` and its prompt lists `crm` with its path and access
