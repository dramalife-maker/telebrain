## ADDED Requirements

### Requirement: Permission titles of current claude-agent-acp are recognized

Every gate that allows telebrain MCP tools by permission title (agent schedules, followups, short-lived agents and advice discussion turns) SHALL recognize the title form `telebrain: <tool>` in addition to the forms it already recognizes. A title naming another MCP server in the same form SHALL still be refused as an unknown tool.

#### Scenario: Schedule sends its message with the new title form

- **GIVEN** an agent schedule whose agent requests permission with the title `telebrain: send_message`
- **WHEN** the schedule runs
- **THEN** the request is allowed and the schedule message is delivered

#### Scenario: Other server is still refused

- **WHEN** an agent schedule requests permission with the title `other: send_message`
- **THEN** the request is refused as an unknown tool
