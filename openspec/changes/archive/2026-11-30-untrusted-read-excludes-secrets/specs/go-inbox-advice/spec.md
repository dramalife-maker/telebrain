## ADDED Requirements

### Requirement: Untrusted turns cannot read secret files

During a turn whose prompt contains untrusted inbox content, the permission gate SHALL refuse reads and searches that target database files (`*.db`, `*.db-wal`, `*.db-shm`, `*.db.bak-*`, `*.brain-replied`), session files (`*.session`, `*.session.tmp`, `telegram_user*.session*`), environment files (`.env`, `.env.*`), or any path with a `logs` or `webview` segment, even when the path lies inside a registered project folder. A refused read SHALL be recorded in the audit log. Turns without untrusted content SHALL be unaffected.

#### Scenario: Database inside a registered project

- **GIVEN** the project `telebrain` is registered at a folder that contains `telebrain.db`
- **WHEN** an advice discussion turn asks to read `telebrain.db`
- **THEN** the gate refuses the read and the audit log records it

#### Scenario: Ordinary source file still readable

- **WHEN** the same turn asks to read `README.md` in that project
- **THEN** the gate allows the read

#### Scenario: Normal turn unaffected

- **WHEN** a normal brain turn without untrusted content reads a file in a writable project
- **THEN** the existing rules apply unchanged
