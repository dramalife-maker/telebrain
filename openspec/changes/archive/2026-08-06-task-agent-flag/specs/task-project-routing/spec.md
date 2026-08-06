## ADDED Requirements

### Requirement: /task can select which agent executes the new topic's session

`/task` SHALL accept an optional `--agent <name>` flag positioned immediately after `/task` and before the task description. When `<name>` matches a key in `config.agents` that is `enabled: true`, the system SHALL open the new topic's session using that agent's backend, and SHALL use that agent's own `model` and `effort` (from `config.agents.<name>`) instead of `BrainConfig.model`/`BrainConfig.effort`. The system SHALL persist `<name>` as the `agent` column of the `sessions` row for that `(chat_id, thread_id)`. When `/task` is sent without `--agent`, the system SHALL use the brain's default agent (`BrainConfig.agent`), unchanged from prior behavior.

#### Scenario: A valid --agent selects the backend, model, and effort for the new session

- **WHEN** a user sends `/task --agent cursor 到 crm-tool 專案中，執行 crm 更新流程` and `cursor` is an `enabled: true` key in `config.agents`
- **THEN** the new topic's session is opened using the `cursor` backend, with `model` and `effort` taken from `config.agents.cursor`
- **AND** the `sessions` row for that `(chat_id, thread_id)` has `agent` set to `"cursor"`

#### Scenario: No --agent flag uses the brain's default agent

- **WHEN** a user sends `/task 到 crm-tool 專案中，執行 crm 更新流程` with no `--agent` flag
- **THEN** the new topic's session is opened using the brain's default agent, backend, model, and effort — unchanged from behavior before this requirement

### Requirement: An invalid or disabled --agent name is rejected without opening a topic

When `/task --agent <name> ...` is received and `<name>` does not match any key in `config.agents`, or matches a key whose `enabled` is `false`, the system SHALL NOT open a new topic, SHALL NOT invoke project extraction or task execution, and SHALL reply with a usage message listing the currently available agent names. This determination SHALL be made entirely on the deterministic command-parsing path, without involving the brain.

#### Scenario: Unknown agent name is rejected

- **WHEN** a user sends `/task --agent not-a-real-agent 到 crm-tool 專案中，執行 crm 更新流程`
- **THEN** no new topic is opened
- **AND** the user receives a usage reply listing the currently available agent names
- **AND** no project extraction or task execution occurs

#### Scenario: Disabled agent name is rejected

- **WHEN** a user sends `/task --agent <name> <description>` and `<name>` exists in `config.agents` with `enabled: false`
- **THEN** the request is rejected the same way as an unknown agent name

### Requirement: Resuming an agent-scoped thread session re-derives backend and model/effort from the persisted agent

When a `(chat_id, thread_id)` session is resumed and its `sessions` row has a non-default `agent` value that still matches an `enabled: true` key in `config.agents`, the system SHALL use that agent's backend, `model`, and `effort` for the `resume_session()` call, even when the caller triggering the resume did not itself specify an agent.

#### Scenario: A follow-up message in an agent-scoped topic resumes with the correct agent

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row has `agent` set to `"cursor"`, `cursor` is still `enabled: true`, and no live in-memory session exists
- **THEN** `resume_session()` is called using the `cursor` backend, with `model` and `effort` from `config.agents.cursor`

### Requirement: An agent removed or disabled before resume falls back to the brain's default agent

When a `(chat_id, thread_id)` session is resumed and its `sessions` row references an `agent` value that no longer matches any `enabled: true` key in `config.agents`, the system SHALL fall back to the brain's default agent, backend, model, and effort for that resume, and SHALL NOT block or error the triggering message.

#### Scenario: The persisted agent was removed or disabled before resume

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row references an `agent` that no longer matches any `enabled: true` key in `config.agents`
- **THEN** the system resumes the session using the brain's default agent, backend, model, and effort
- **AND** the triggering message is still processed without an error reply

## MODIFIED Requirements

### Requirement: /task extracts a matching project and a condensed title from free text

When `/task <description>` is received with a non-empty `description` — the text following `/task`, with any leading `--agent <name>` flag already removed — the system SHALL open a one-shot session in `SessionMode.PLAN` on the brain's default backend, without registering it in the session registry, to extract a candidate project reference and a condensed topic title from `description`. The extraction prompt SHALL include the current `name`, `description`, and `aliases` of every `enabled` row in the `projects` table. The system SHALL close the one-shot session after extraction completes. The extraction step SHALL always use the brain's default backend, regardless of any `--agent` flag on the `/task` command.

#### Scenario: Description references a registered project by name

- **WHEN** a user sends `/task 到 crm-tool 專案中，執行 crm 更新流程` and a project named `crm-tool` is registered and enabled
- **THEN** the extraction resolves to that project and a condensed title (not the raw description truncated at 128 characters)

#### Scenario: Description does not reference any registered project

- **WHEN** a user sends `/task 幫我看一下今天的行程` and no registered project name or alias appears in the text
- **THEN** the extraction resolves to no project, with a condensed title derived from the description

#### Scenario: Extraction input excludes the --agent flag

- **WHEN** a user sends `/task --agent cursor 到 crm-tool 專案中，執行 crm 更新流程`
- **THEN** the text passed to extraction is `到 crm-tool 專案中，執行 crm 更新流程`, not the raw command text including `--agent cursor`
- **AND** the extraction session itself still runs on the brain's default backend, not `cursor`

### Requirement: /task auto-executes the original description in the newly opened session

After the new topic's session is opened (with or without a matched project, and using whichever agent was selected via `--agent` or the brain's default), the system SHALL send the full, unmodified `description` — the text following `/task`, with any leading `--agent <name>` flag already removed — as the first prompt to that session, following the same placeholder-message, streamed-reply-collection, timeout, and error-handling flow used for ordinary conversation turns. The reply the group receives from the `/task` command itself SHALL only confirm that a new topic was opened; it SHALL NOT wait for the task execution to complete. The execution result SHALL appear as an edited reply inside the new topic.

#### Scenario: Task description executes automatically after topic creation

- **WHEN** `/task 到 crm-tool 專案中，執行 crm 更新流程` opens a new topic
- **THEN** the group that issued `/task` receives a short confirmation that the topic was opened
- **AND** the new topic receives a placeholder message that is later edited to the agent's execution result for the full original description

#### Scenario: Execution prompt excludes the --agent flag

- **WHEN** `/task --agent cursor 到 crm-tool 專案中，執行 crm 更新流程` opens a new topic
- **THEN** the prompt sent to the new session is `到 crm-tool 專案中，執行 crm 更新流程`, not the raw command text including `--agent cursor`
