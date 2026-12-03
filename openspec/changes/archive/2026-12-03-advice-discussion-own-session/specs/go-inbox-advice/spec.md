## REMOVED Requirements

### Requirement: Discussion turns use the read-only gate in every session

**Reason**: The owner decided on 2026-12-03 that advice discussion turns get the permissions of the home conversation, in their own advice session.

**Migration**: Advice discussion permissions are defined by `advice-discussion-session` "Advice sessions have the permissions of the home conversation".

### Requirement: Untrusted turns cannot read secret files

**Reason**: Only advice discussion turns could read files while carrying untrusted inbox content; they now have the permissions of the home conversation, and analysis turns refuse every tool.

**Migration**: None. Analysis and re-evaluation turns stay isolated with every tool refused.

## MODIFIED Requirements

### Requirement: Untrusted turns need a backend that asks before every tool

A turn whose prompt contains untrusted inbox content, other than an advice discussion turn, SHALL start only on a backend that both declares permission-gate enforcement and supports asking before every tool. Any other backend SHALL be refused with the gated-agent error before a process starts, and the refusal SHALL be recorded where that operation records its failures. Inbox support reported by the setup agents API SHALL follow the same rule. Advice discussion turns SHALL follow `advice-discussion-session`.

#### Scenario: Cursor brain with advice analysis

- **GIVEN** the brain agent uses a cursor provider
- **WHEN** an advice analysis turn would start
- **THEN** no process starts and the operation fails with the gated-agent error

#### Scenario: Claude Code still allowed

- **GIVEN** the analysis agent uses a claude-code provider
- **WHEN** an advice analysis turn starts
- **THEN** it runs with every tool requiring permission

#### Scenario: Setup reports limited inbox support

- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `cursor` and `agy` report inbox support false

### Requirement: Codex runs isolated inbox analysis turns without shell or write access

A codex turn for the digest classifier, advice analysis, advice re-evaluation or group re-evaluation SHALL start a new thread that is never resumed, SHALL run with codex's read-only sandbox and approvals never requested, SHALL NOT pass the bypass flag, SHALL disable codex's shell and other built-in local tools and web search through codex flags, SHALL NOT load the user's codex configuration file, and SHALL NOT mount the telebrain MCP server. Advice discussion turns on codex SHALL follow `advice-discussion-session`. Other codex turns SHALL keep their current flags. The codex limitation text SHALL warn the operator to watch for prompt injection in chats.

#### Scenario: Advice analysis on codex

- **GIVEN** the analysis agent uses a codex provider
- **WHEN** an advice analysis turn runs
- **THEN** the codex process starts a new thread with `--sandbox read-only`, the built-in tools disabled, `--ignore-user-config`, no telebrain MCP server, and without `--dangerously-bypass-approvals-and-sandbox`, and the analysis completes

#### Scenario: No file is changed

- **WHEN** the model in that turn tries to create or modify a file
- **THEN** no file is created or modified

#### Scenario: Codex discussion runs like the home session

- **GIVEN** the brain agent uses a codex provider
- **WHEN** an operator reply to an advice starts a discussion turn
- **THEN** the turn runs in the session of that advice with the flags of a home conversation session

#### Scenario: Ordinary turn unchanged

- **WHEN** a normal brain conversation turn runs on codex
- **THEN** the process is started with the same flags as before
