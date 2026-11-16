## ADDED Requirements

### Requirement: Read-only project access during advice discussion turns

While the brain answers a message that belongs to an advice discussion, the brain permission gate SHALL allow file read, search and listing requests only when every requested path, after normalization, lies inside the folder of an enabled project, and SHALL deny and write an audit entry for requests that write, edit, delete or execute, read outside every enabled project folder, or whose paths cannot be determined. Allowlisted MCP tools SHALL stay allowed. The prompt of that turn SHALL list the enabled projects with their folders and state that they may be read but not changed, or state that no project can be read when none is enabled. Outside advice discussion turns the gate and prompt SHALL behave as before. When a brain agent profile does not ask permission for reads and cannot be configured to, that profile SHALL NOT be told it may read projects.

#### Scenario: Read inside an enabled project

- **GIVEN** enabled project `crm` at `E:\work\crm`
- **WHEN** during an advice discussion turn the brain asks to read `E:\work\crm\src\rank.ts`
- **THEN** the request is allowed

#### Scenario: Write is denied

- **WHEN** during an advice discussion turn the brain asks to edit `E:\work\crm\src\rank.ts`
- **THEN** the request is denied and an audit entry is written

#### Scenario: Similar path prefix is outside

- **GIVEN** enabled project `crm` at `E:\work\crm`
- **WHEN** during an advice discussion turn the brain asks to read `E:\work\crm-old\notes.md`
- **THEN** the request is denied

#### Scenario: Ordinary turn unchanged

- **WHEN** outside an advice discussion turn the brain sends any permission request
- **THEN** the gate decides as it did before this change
