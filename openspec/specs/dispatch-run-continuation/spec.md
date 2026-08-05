# dispatch-run-continuation Specification

## Purpose

TBD - created by archiving change 'dispatch-resume-run'. Update Purpose after archive.

## Requirements

### Requirement: Dispatch continues an existing task topic

The `dispatch` tool SHALL accept an optional `resume_run` parameter identifying a run
whose topic the new work belongs to. When `resume_run` is supplied and accepted, the
created run SHALL carry the `message_thread_id` of that run''s topic, so the executor
reuses the existing topic instead of opening a new one. When `resume_run` is omitted,
`dispatch` SHALL behave exactly as before: the created run carries no
`message_thread_id` and no `resume_session_id`.

#### Scenario: Continuation reuses the topic

- **WHEN** `dispatch` is called with `resume_run` pointing at a run that has a topic
- **THEN** the created run records that topic''s `message_thread_id`
- **AND** no new topic is opened for it

#### Scenario: Omitting resume_run opens a new topic

- **WHEN** `dispatch` is called without `resume_run`
- **THEN** the created run records no `message_thread_id` and no `resume_session_id`


<!-- @trace
source: dispatch-resume-run
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - src/telebrain/agents/acp.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/db/store.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_executor.py
  - tests/test_brain.py
  - tests/test_acp.py
-->

---
### Requirement: Continuation resolves through the topic, not the referenced run

`dispatch` SHALL use `resume_run` only to locate the topic. The agent session,
project, and agent to inherit SHALL be taken from the most recent run in that topic.
Any run id belonging to the same topic SHALL therefore produce the same outcome.

#### Scenario: Older run id resolves to the latest session

- **WHEN** `dispatch` is called with `resume_run` set to the first run of a topic that
  already has later runs
- **THEN** the created run inherits the agent session of the most recent run in that topic

##### Example: three runs in one topic

- **GIVEN** topic `T` contains run #7 (session `s1`), run #9 (session `s2`), and run #12 (session `s3`), all finished
- **WHEN** `dispatch` is called with `resume_run=7`
- **THEN** the created run records `resume_session_id = s3`
- **AND** calling `dispatch` with `resume_run=12` instead produces the same `resume_session_id`

#### Scenario: Topic without any usable session still continues

- **WHEN** the most recent run in the referenced topic has neither `acp_session_id` nor
  `resume_session_id`
- **THEN** `dispatch` still creates the run in that topic
- **AND** the created run records no `resume_session_id`


<!-- @trace
source: dispatch-resume-run
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - src/telebrain/agents/acp.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/db/store.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_executor.py
  - tests/test_brain.py
  - tests/test_acp.py
-->

---
### Requirement: Continuation inherits the agent and honours the requested mode

When `resume_run` is accepted and the caller supplies an `agent` that differs from the
agent of the most recent run in that topic, `dispatch` SHALL ignore the supplied
`agent` and inherit the existing one, because agent session identifiers are not
portable across agents. The `mode` argument of the current call SHALL always be
honoured and SHALL NOT be inherited from the referenced run.

#### Scenario: Conflicting agent is ignored

- **WHEN** `dispatch` is called with `resume_run` and an `agent` different from the
  topic''s current agent
- **THEN** the created run records the topic''s existing agent
- **AND** no error is returned

#### Scenario: Mode comes from the current call

- **WHEN** `dispatch` is called with `resume_run` referencing a topic created with
  `mode='do'` and the current call passes `mode='investigate'`
- **THEN** the created run is an investigate run


<!-- @trace
source: dispatch-resume-run
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - src/telebrain/agents/acp.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/db/store.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_executor.py
  - tests/test_brain.py
  - tests/test_acp.py
-->

---
### Requirement: Dispatch rejects unusable continuation targets

`dispatch` SHALL reject a continuation request without creating any run, returning a
message that tells the caller what is wrong, when any of the following holds: the
`resume_run` id does not exist; the referenced run has no `message_thread_id`; the
project of the topic''s most recent run differs from the project of the current call;
the topic still has a run whose status is `pending`, `running`, or `waiting_input`.

#### Scenario: Unknown run id

- **WHEN** `dispatch` is called with a `resume_run` id that is not in the runs table
- **THEN** no run is created
- **AND** the returned message states that the run id was not found

#### Scenario: Referenced run never got a topic

- **WHEN** the referenced run has no `message_thread_id`
- **THEN** no run is created
- **AND** the returned message states that it has no topic to continue

#### Scenario: Project mismatch

- **WHEN** the topic''s most recent run belongs to a different project than the
  `project` argument of the current call
- **THEN** no run is created
- **AND** the returned message names the project the topic belongs to

#### Scenario: Topic still busy

- **WHEN** the referenced topic has a run with status `pending`, `running`, or
  `waiting_input`
- **THEN** no run is created
- **AND** the returned message states that the earlier work has not finished


<!-- @trace
source: dispatch-resume-run
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - src/telebrain/agents/acp.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/db/store.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_executor.py
  - tests/test_brain.py
  - tests/test_acp.py
-->

---
### Requirement: One topic displays one run number

Progress messages and final reports SHALL identify work by the lowest run id sharing
the topic, which is the run that caused the topic to be created. The topic title, the
progress message header, and the final report SHALL therefore all show the same
number, regardless of how many runs the topic accumulates. Log records SHALL keep
using the real run id.

#### Scenario: Later run reports under the topic number

- **WHEN** a run executes in a topic that an earlier run created
- **THEN** its progress header and final report show the earlier run''s id

##### Example: numbering across three turns

| Turn | Real run id | Number shown in topic title, progress header and report |
| ---- | ----------- | ------------------------------------------------------- |
| 1st  | 7           | 7                                                       |
| 2nd  | 9           | 7                                                       |
| 3rd  | 12          | 7                                                       |

#### Scenario: First run in a new topic

- **WHEN** a run opens a new topic
- **THEN** the number shown is its own run id

<!-- @trace
source: dispatch-resume-run
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - src/telebrain/agents/acp.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/db/store.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_executor.py
  - tests/test_brain.py
  - tests/test_acp.py
-->