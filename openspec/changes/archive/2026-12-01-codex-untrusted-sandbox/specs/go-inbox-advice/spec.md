## ADDED Requirements

### Requirement: Codex runs isolated inbox analysis turns without shell or write access

A codex turn for the digest classifier, advice analysis, advice re-evaluation or group re-evaluation SHALL start a new thread that is never resumed, SHALL run with codex's read-only sandbox and approvals never requested, SHALL NOT pass the bypass flag, SHALL disable codex's shell and other built-in local tools and web search through codex flags, SHALL NOT load the user's codex configuration file, and SHALL NOT mount the telebrain MCP server. Advice discussion turns on codex SHALL still be refused, and the kiro backend SHALL still be refused for every untrusted turn. Other codex turns SHALL keep their current flags. The codex limitation text SHALL warn the operator to watch for prompt injection in chats.

#### Scenario: Advice analysis on codex

- **GIVEN** the analysis agent uses a codex provider
- **WHEN** an advice analysis turn runs
- **THEN** the codex process starts a new thread with `--sandbox read-only`, the built-in tools disabled, `--ignore-user-config`, no telebrain MCP server, and without `--dangerously-bypass-approvals-and-sandbox`, and the analysis completes

#### Scenario: No file is changed

- **WHEN** the model in that turn tries to create or modify a file
- **THEN** no file is created or modified

#### Scenario: Discussion still refused

- **GIVEN** the brain agent uses a codex provider
- **WHEN** an operator reply to an advice would start a discussion turn
- **THEN** the turn is refused with the existing gated-agent error

#### Scenario: Ordinary turn unchanged

- **WHEN** a normal brain conversation turn runs on codex
- **THEN** the process is started with the same flags as before
