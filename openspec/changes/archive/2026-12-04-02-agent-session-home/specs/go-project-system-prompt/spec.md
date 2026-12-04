## MODIFIED Requirements

### Requirement: Project API parity

The Go implementation SHALL store projects with the same fields as the Rust implementation except the removed `system_prompt`, SHALL serve `/api/projects` with the same paths, JSON shape without `system_prompt`, and status codes, and SHALL publish the corresponding event topic after a project write commits.

#### Scenario: Projects are listed

- **WHEN** a contract test configures enabled projects and calls `GET /api/projects` on the Go executable
- **THEN** the response lists the projects without a `system_prompt` field

### Requirement: Project switch and system prompt command parity

The Go implementation SHALL handle `/system` for the configured admin with the same parsing, replies and session effects as the Rust implementation: setting a thread system prompt SHALL send it to the live session immediately, and a freshly created or rebuilt session SHALL receive the thread system prompt layer. `/project switch` and the project default system prompt commands SHALL NOT exist; a message using them SHALL get the unknown-command reply.

#### Scenario: System prompt contract tests

- **WHEN** `Test_System_SetOverwriteClearAndSend` runs against the Go executable
- **THEN** it passes

#### Scenario: Removed project commands

- **WHEN** the admin sends `/project switch crm`
- **THEN** the reply is the unknown-command reply and no session changes
