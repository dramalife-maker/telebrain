## MODIFIED Requirements

### Requirement: Agent schedule triggers execute via the catalog agent

When a schedule with `kind=agent` triggers, the system SHALL look up the agent catalog entry keyed by `agent_type`, SHALL launch it with its provider's kind, effective command, effective args and environment variables, and SHALL override the entry's `model` with `agent_model` when `agent_model` is non-`NULL`. The system SHALL apply the existing schedule permission handling, since no interactive user is available to answer a permission prompt at trigger time. When opening the agent ACP session for that trigger, the system SHALL pass the telebrain built-in MCP server in `mcp_servers` (hybrid attach). The resulting output SHALL be sent to the schedule's `chat_id`/`message_thread_id`.

#### Scenario: An agent schedule fires with an explicit model override

- **WHEN** an `agent` schedule with a non-null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` through its provider using `agent_model` in place of the catalog entry's configured model, and SHALL send the execution result to the schedule's `chat_id`/`message_thread_id`

#### Scenario: An agent schedule fires with no model override

- **WHEN** an `agent` schedule with a null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` using that catalog entry's configured default model

#### Scenario: Agent schedule session receives telebrain MCP

- **WHEN** an `agent` schedule triggers
- **THEN** the ACP session open for that trigger includes the telebrain built-in MCP server in `mcp_servers`
