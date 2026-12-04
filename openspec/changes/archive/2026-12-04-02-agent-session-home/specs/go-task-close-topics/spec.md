## REMOVED Requirements

### Requirement: Task command parity

**Reason**: `/task` routes a new topic to a bound project, and topic-to-project binding is removed. The owner confirmed the removal on 2026-12-03 with no replacement command.

**Migration**: Open a topic and talk to an agent whose accessible projects or home cover the work.

## MODIFIED Requirements

### Requirement: Project writable gate parity

The Go implementation SHALL decide permission requests of conversation sessions as defined in `agent-session-home` "Permissions follow the home and the accessible projects": a file-editing request whose target lies in a read-only accessible project or outside the home and every writable accessible project SHALL be denied and recorded in the audit log; file-editing inside a writable accessible project SHALL be allowed; reads, shell execution, MCP tools, `Skill` and `ToolSearch` SHALL be allowed. The gate SHALL apply to every conversation session, including resumed sessions.

#### Scenario: Write on a read-only project is denied

- **GIVEN** the session's agent may access a project with `writable` false
- **WHEN** the agent requests a file edit inside that project
- **THEN** the request is denied and an audit log entry is recorded

#### Scenario: Execute on a writable project is allowed

- **GIVEN** the session's agent may access a project with `writable` true
- **WHEN** the agent requests a shell command or a file edit inside that project
- **THEN** the request is allowed
