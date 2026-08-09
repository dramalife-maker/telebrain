## ADDED Requirements

### Requirement: Caller can force-execute an active schedule immediately without advancing lifecycle

The system SHALL expose an MCP tool named `schedule_execute` that accepts a `schedule_id`. When the identified schedule exists and has `status` equal to `active`, the system SHALL immediately perform one execution using the same kind-specific behavior as a normal schedule trigger (`static` sends the prompt content verbatim to the bound chat/thread; `agent` opens a fresh catalog-agent session with schedule permission semantics and does not persist a run record or resume a prior session), and SHALL report success or failure to the bound chat/thread using the same notification paths as schedule triggers. The system SHALL NOT update that schedule's `next_run` or `status` as part of this forced execution (including NOT marking a one-shot schedule done). When the id is unknown or the schedule is not `active`, the tool SHALL return an error string and SHALL NOT execute.

#### Scenario: Force-execute active static schedule leaves next_run and status unchanged

- **WHEN** an active `static` schedule exists with a future `next_run`
- **AND** the caller invokes `schedule_execute` with that schedule's id
- **THEN** the system sends that schedule's prompt content to the bound chat/thread
- **AND** the schedule's `next_run` and `status` remain unchanged

#### Scenario: Force-execute active agent schedule leaves lifecycle unchanged

- **WHEN** an active `agent` schedule exists
- **AND** the caller invokes `schedule_execute` with that schedule's id
- **THEN** the system runs one fresh agent session for that schedule's prompt
- **AND** the schedule's `next_run` and `status` remain unchanged
- **AND** no durable run/history row is created for that execution

#### Scenario: Unknown schedule id is rejected

- **WHEN** the caller invokes `schedule_execute` with an id that does not exist
- **THEN** the tool returns an error
- **AND** no chat notification is required for that rejection

#### Scenario: Non-active schedule is rejected

- **WHEN** the caller invokes `schedule_execute` for a schedule whose `status` is not `active`
- **THEN** the tool returns an error
- **AND** the system does not send the schedule prompt or start an agent session

##### Example: lifecycle preservation

| before status | before next_run | execute result | after status | after next_run |
| ------------- | --------------- | -------------- | ------------ | -------------- |
| active | future time T | runs once | active | T (unchanged) |
| done | null/any | error | done | unchanged |
| active (missing id) | — | error | — | — |

### Requirement: schedule_execute is available to the resident brain

The `schedule_execute` tool name SHALL be included in the telebrain MCP tool allowlist used by the resident brain (the same mechanism as other `schedule_*` tools). The tool result SHALL be a short status string and SHALL NOT be required to contain the full static prompt body or the full agent transcript.

#### Scenario: Allowlisted permission titles include schedule_execute

- **WHEN** the brain permission gate evaluates an allowlisted title for `schedule_execute`
- **THEN** the gate allows that ask

#### Scenario: Tool result stays short on success

- **WHEN** `schedule_execute` succeeds for an active schedule
- **THEN** the tool result identifies success and the schedule id
- **AND** the tool result is not required to include the entire delivered prompt or agent output
