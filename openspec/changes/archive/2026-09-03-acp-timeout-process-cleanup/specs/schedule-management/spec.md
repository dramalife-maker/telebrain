## MODIFIED Requirements

### Requirement: Schedule trigger failures are reported via chat, not silently persisted

When execution of a triggered schedule (static send or agent execution) raises an error, the system SHALL send a failure notification identifying the schedule to the schedule's `chat_id`/`message_thread_id`. The system SHALL NOT allow a trigger failure to be recorded only in application logs or the database without also notifying the chat. A bounded-timeout abandonment of an agent execution (initialization handshake or prompt execution exceeding its configured limit) SHALL be treated as an execution error for the purposes of this requirement, and SHALL be reported through the same chat notification path as any other execution failure.

#### Scenario: An agent schedule's execution raises an error

- **WHEN** an `agent` schedule's catalog agent execution raises an exception during a trigger
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`

#### Scenario: An agent schedule's execution times out

- **WHEN** an `agent` schedule's catalog agent execution is abandoned due to exceeding its initialization or prompt-execution timeout
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`, using the same notification path as a non-timeout execution error

### Requirement: Caller can force-execute an active schedule immediately without advancing lifecycle

The system SHALL expose an MCP tool named `schedule_execute` that accepts a `schedule_id`. When the identified schedule exists and has `status` equal to `active`, the system SHALL immediately perform one execution using the same kind-specific behavior as a normal schedule trigger (`static` sends the prompt content verbatim to the bound chat/thread; `agent` opens a fresh catalog-agent session with schedule permission semantics and does not persist a run record or resume a prior session), and SHALL report success or failure to the bound chat/thread using the same notification paths as schedule triggers. The system SHALL NOT update that schedule's `next_run` or `status` as part of this forced execution (including NOT marking a one-shot schedule done). When the id is unknown or the schedule is not `active`, the tool SHALL return an error string and SHALL NOT execute. When the forced execution is abandoned due to a bounded timeout (initialization handshake or prompt execution), the tool's returned string SHALL explicitly state that the execution timed out, SHALL include the elapsed timeout threshold in seconds, and SHALL state that the underlying process has been terminated and cleaned up.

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

#### Scenario: Forced execution times out during initialization or prompt execution

- **WHEN** the caller invokes `schedule_execute` for an active `agent` schedule
- **AND** the resulting agent execution is abandoned due to exceeding its initialization or prompt-execution timeout
- **THEN** the tool's returned string SHALL state that the execution timed out
- **AND** the returned string SHALL include the timeout threshold in seconds that was exceeded
- **AND** the returned string SHALL state that the underlying process has been terminated and cleaned up
- **AND** the schedule's `next_run` and `status` SHALL remain unchanged

##### Example: lifecycle preservation

| before status | before next_run | execute result | after status | after next_run |
| ------------- | --------------- | -------------- | ------------ | -------------- |
| active | future time T | runs once | active | T (unchanged) |
| done | null/any | error | done | unchanged |
| active (missing id) | — | error | — | — |
| active (agent times out) | future time T | timeout error, process cleaned up | active | T (unchanged) |
