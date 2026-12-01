## MODIFIED Requirements

### Requirement: Read-only project access during advice discussion turns

While the brain answers a message that belongs to an advice discussion in a session not bound to a project, the prompt of that turn SHALL list the enabled projects with their folders and state that they may be read but not changed, or state that no project can be read when none is enabled, for every brain agent profile. When the brain agent asks permission during that turn, the gate SHALL allow file read, search and listing requests only when every requested path, after normalization, lies inside the folder of an enabled project, and SHALL deny and write an audit entry for requests that write, edit, delete or execute, read outside every enabled project folder, or whose paths cannot be determined. Allowlisted MCP tools SHALL stay allowed. Requests from agents that do not ask permission are not checked by the gate. Outside advice discussion turns the gate and prompt SHALL behave as before.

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

#### Scenario: Every profile is told

- **GIVEN** the brain agent profile is `cursor`
- **WHEN** the brain answers an advice discussion message
- **THEN** the prompt lists the readable enabled projects
