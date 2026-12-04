## MODIFIED Requirements

### Requirement: Permission titles of current claude-agent-acp are recognized

Every gate that allows telebrain MCP tools by permission title (agent schedules, followups, short-lived agents and advice discussion turns) SHALL recognize the title form `telebrain: <tool>` in addition to the forms it already recognizes. Agent schedule and followup sessions SHALL allow a title naming another MCP server in the same form, as part of the unattended permission rule in `schedule-management` "Agent schedule triggers execute via the catalog agent", and an agent schedule session SHALL refuse telebrain tools reserved for followup runs such as `telebrain: followup_complete`. Other gates SHALL keep their current handling of a title naming another MCP server.

#### Scenario: Schedule sends its message with the new title form

- **GIVEN** an agent schedule whose agent requests permission with the title `telebrain: send_message`
- **WHEN** the schedule runs
- **THEN** the request is allowed and the schedule message is delivered

#### Scenario: Other server is allowed in a schedule

- **WHEN** an agent schedule requests permission with the title `other: send_message` and `other` is an MCP server attached to that session
- **THEN** the request is allowed

#### Scenario: Followup-only tool is refused in a schedule

- **WHEN** an agent schedule requests permission with the title `telebrain: followup_complete`
- **THEN** the request is refused
