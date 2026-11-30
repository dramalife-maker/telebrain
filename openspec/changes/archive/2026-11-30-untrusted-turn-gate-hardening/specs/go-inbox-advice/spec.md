## ADDED Requirements

### Requirement: Discussion turns use the read-only gate in every session

An advice discussion turn SHALL use the read-only discussion gate whether or not its conversation is bound to a project: only reads, searches and telebrain's own permitted MCP tools SHALL be allowed; execute, fetch, edit, move, delete and every other kind SHALL be refused; and reads SHALL be allowed only inside registered project folders and outside the secret-file patterns. Every operation that can touch files, run commands, reach the network or call an MCP tool during such a turn SHALL pass through this gate; an operation the agent performs without asking SHALL be prevented by how the agent is launched or by the server side.

#### Scenario: Bound session discussion cannot run commands

- **GIVEN** a conversation bound to the writable project `telebrain`
- **WHEN** an advice discussion turn in it requests an execute operation
- **THEN** the gate refuses it

#### Scenario: Bound session discussion cannot fetch

- **WHEN** that turn requests a fetch
- **THEN** the gate refuses it

#### Scenario: Unasked read is not possible

- **WHEN** the agent in that turn tries to read `telebrain.db` in its working directory without asking for permission
- **THEN** the content does not reach the agent
