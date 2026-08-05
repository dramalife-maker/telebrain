## REMOVED Requirements

### Requirement: Dispatch continues an existing task topic

**Reason**: The `dispatch` tool is no longer available to agents. Session-per-thread sessions (see `thread-scoped-sessions`) keep one live session per topic for the topic's lifetime, so an agent continues work by prompting that session directly instead of dispatching a new run with `resume_run`.

**Migration**: There is no agent-facing replacement for `resume_run`; agents continue a topic's conversation directly within its existing session. If a future change reintroduces multi-run topics, it SHALL define a new mechanism rather than restoring `dispatch`.

#### Scenario: dispatch is no longer callable

- **WHEN** an agent attempts to call a tool named `dispatch` with a `resume_run` argument
- **THEN** no such tool exists in the agent's available MCP tools

### Requirement: Continuation resolves through the topic, not the referenced run

**Reason**: This requirement only had meaning as a rule for resolving `resume_run` targets on the removed `dispatch` tool. With one session per topic, there is no separate "run" to resolve.

**Migration**: None; the concept of multiple runs per topic no longer applies.

#### Scenario: No run-resolution behavior remains

- **WHEN** a topic's session is prompted for follow-up work
- **THEN** the system resolves it as a direct prompt to that topic's existing session, without any `resume_run` lookup

### Requirement: Continuation inherits the agent and honours the requested mode

**Reason**: This requirement governed how `dispatch` inherited `agent`/`mode` across runs within a topic. With `dispatch` removed, there are no separate runs within a topic to inherit settings across.

**Migration**: A topic's session is opened once with a fixed agent and mode; there is no per-run override to reconcile.

#### Scenario: No per-run agent/mode override remains

- **WHEN** a topic's session continues handling messages
- **THEN** the agent and mode remain the ones the session was opened with, with no mechanism to override them per follow-up message

### Requirement: Dispatch rejects unusable continuation targets

**Reason**: These rejection rules only applied to `resume_run` validation on the removed `dispatch` tool.

**Migration**: None; without `resume_run`, there is no continuation target to validate.

#### Scenario: No continuation-target validation remains

- **WHEN** a topic's session is prompted for follow-up work
- **THEN** the system performs no `resume_run` id lookup or validation, since no such argument exists

### Requirement: One topic displays one run number

**Reason**: This numbering rule existed to keep multiple `dispatch`-created runs within one topic displayed under a single consistent number. Without `dispatch`, a topic no longer accumulates multiple runs.

**Migration**: A future change SHALL define its own topic-identification scheme if slash-command-created topics need a displayed number; this requirement's rule is not carried forward as-is.

#### Scenario: No multi-run numbering remains

- **WHEN** a topic is opened via the slash command described in `thread-scoped-sessions`
- **THEN** the system does not track or display a run number derived from multiple runs sharing that topic
