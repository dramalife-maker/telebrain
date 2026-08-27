## MODIFIED Requirements

### Requirement: Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag

For a session whose `(chat_id, thread_id)` has a known, non-`NULL` project, the system SHALL evaluate permission requests that are not in the MCP allowed-titles whitelist using `permissions.decide()` with `Context(trigger=Trigger.CHAT, writable=<project.writable>, is_self=False, in_scope=True)`. `Decision.ALLOW` SHALL permit the action; `Decision.DENY` SHALL deny it and SHALL record an `audit_log` entry. For a session with no known project (including ordinary, non-`/task` conversation), permission evaluation SHALL be unchanged from before this change.

#### Scenario: Read action on a read-only project is allowed

- **WHEN** a project-scoped session for a project with `writable=0` requests a `read` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: Write action on a read-only project is denied

- **WHEN** a project-scoped session for a project with `writable=0` requests a `write` action that is not in the MCP whitelist
- **THEN** the action is denied
- **AND** an `audit_log` entry is recorded

#### Scenario: Execute action on a read-only project is allowed

- **WHEN** a project-scoped session for a project with `writable=0` requests an `execute` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: Write or execute action on a writable project is allowed

- **WHEN** a project-scoped session for a project with `writable=1` requests a `write` or `execute` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: MCP-whitelisted actions bypass project gating

- **WHEN** a project-scoped session requests an action whose title is in the MCP allowed-titles whitelist
- **THEN** the action is allowed, independent of the project's `writable` flag
