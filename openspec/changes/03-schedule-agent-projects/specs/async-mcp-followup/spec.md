## MODIFIED Requirements

### Requirement: Brain can create cancel and list followups via MCP

The telebrain MCP server SHALL expose `followup_add`, `followup_list`, and `followup_cancel`. `followup_add` SHALL require non-empty `title`, `prompt`, `chat_id`, and a catalog-valid `agent_type`; it SHALL accept optional `message_thread_id`, `interval_seconds` (default 300, minimum 60), and `agent_model`, and SHALL NOT accept a project. On success it SHALL set `next_run` to approximately now plus `interval_seconds` and `attempt_count` to 0. `followup_list` SHALL return followup rows only. `followup_cancel` SHALL mark an `active` followup as cancelled or done-equivalent so it is no longer due; unknown ids SHALL return an error string without affecting other rows. These tool names SHALL be included in the brain tool allowlist and permission-title generation.

#### Scenario: followup_add schedules the first check about five minutes out

- **WHEN** `followup_add` succeeds with default `interval_seconds`
- **THEN** the new row has `interval_seconds=300`
- **AND** `next_run` is within a small clock skew of now+300 seconds

##### Example: default interval

| Field | Value |
| ----- | ----- |
| interval_seconds omitted | 300 |
| next_run | now + 300s (± few seconds) |

#### Scenario: followup_add rejects unknown agent_type

- **WHEN** `followup_add` is called with an `agent_type` absent from the agent catalog
- **THEN** the tool returns an error string
- **AND** no followup row is inserted

#### Scenario: followup_cancel stops further runs

- **WHEN** an `active` followup id `N` exists
- **AND** a caller invokes `followup_cancel` for `N`
- **THEN** followup `N` is no longer selected as due by the followup runner

### Requirement: Due followups run a fresh short-lived agent

When the followup runner selects an `active` row whose `next_run` is due, the system SHALL open a new catalog-agent ACP session for that row's `agent_type` (with an optional model override), with the agent's home as its working directory and the agent's accessible projects given with the same opening prompt as a conversation session of that agent, SHALL apply the unattended permission rule defined in schedule-management "Agent schedule triggers execute via the catalog agent", SHALL attach the telebrain built-in MCP server via hybrid `mcp_servers`, SHALL NOT resume a prior followup or brain session, and SHALL prompt with the stored followup `prompt` (including enough context for the agent to identify the followup id for completion). The runner SHALL NOT hold the resident brain session lock for the target `(chat_id, message_thread_id)` while only waiting for the followup's future `next_run`. Intermediate progress updates to the user SHALL be delivered through the agent's normal reply channel tools (such as `send_message`) to the followup's bound chat/thread, and SHALL NOT be silent-injected into the resident brain session.

#### Scenario: A due followup opens a fresh agent with telebrain MCP attached

- **WHEN** an `active` followup becomes due
- **THEN** the system starts one new agent session for that followup's `agent_type`
- **AND** the session open includes the telebrain built-in server in `mcp_servers`
- **AND** the resident brain session for that chat/thread is not kept busy solely because the followup was waiting to become due

#### Scenario: Intermediate progress does not notify the brain session

- **WHEN** a followup agent sends a progress update to Telegram during an attempt that does not complete the followup
- **THEN** the resident brain session for that conversation does not receive a followup-result silent prompt for that progress text


#### Scenario: Followup runs in the agent home

- **GIVEN** agent `crm-devops` whose home is `E:\work\crm-tools`
- **WHEN** a followup of `crm-devops` becomes due
- **THEN** its session's working directory is `E:\work\crm-tools`

