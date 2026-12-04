## REMOVED Requirements

### Requirement: A project can have a default system prompt

**Reason**: The owner removed topic-to-project binding and the project system prompt field (2026-12-03).

**Migration**: Agents read a project's own `CLAUDE.md` or `AGENTS.md` when they work on it; `agent-session-home` lists the accessible projects.

## MODIFIED Requirements

### Requirement: A freshly created underlying session receives both system prompt layers

Whenever the system creates a new underlying agent session for a `(chat_id, thread_id)` — whether because none existed, or because a resume attempt failed and a fresh session was opened instead, or because `/agent` rebuilt the session — the system SHALL send, as a standalone `prompt()` turn and before any existing briefing, the `system_prompt` persisted in that session's own `sessions` row (if non-empty). When the underlying session is resumed successfully (not freshly created), the system SHALL NOT resend it, since the resumed session's history already contains it.

#### Scenario: Thread layer is sent

- **WHEN** a fresh session is created for a `(chat_id, thread_id)` whose `sessions` row has `system_prompt` set to `S`
- **THEN** the session receives a `prompt()` turn with `S`

#### Scenario: Successful resume does not resend the layer

- **WHEN** a `(chat_id, thread_id)` session with `system_prompt` set is resumed successfully (not freshly created)
- **THEN** no system-prompt `prompt()` turn is sent for this resume

#### Scenario: Rebuilding a session via /agent also receives the layer

- **WHEN** `/agent <name>` rebuilds the session for a `(chat_id, thread_id)` that has its own `sessions.system_prompt` set
- **THEN** the rebuilt session receives that layer as a `prompt()` turn, as on a fresh open
