## ADDED Requirements

### Requirement: Agent switch summarizes any live session key before close

When a successful `/agent <name>` is about to close a live in-memory session for the current `(chat_id, thread_id)`, including non-main-chat topic keys, the system SHALL first attempt to obtain a plain-text continuation summary from that live ACP session using the same summary turn as TTL and `/reset`, persist it as that row's `sessions.summary` (overwriting any previous value when a non-empty summary is obtained), and only then close the session. The summary turn SHALL instruct the agent to produce only the summary text and SHALL NOT be forwarded to the user as a normal chat reply. When no live in-memory session exists for that key, the system SHALL NOT perform a summary turn as part of this requirement.

#### Scenario: Topic agent switch summarizes before close

- **WHEN** a live topic session exists for `(chat, topic-1)`
- **AND** the user sends a successful `/agent` command in that topic
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that key
- **AND** the user does not receive a separate Telegram message announcing that summarization is in progress

#### Scenario: Main-chat agent switch summarizes before close

- **WHEN** a live main-chat session exists
- **AND** the user sends a successful `/agent` command in that key
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that key

#### Scenario: No live slot skips the summary turn on agent switch

- **WHEN** a successful `/agent` command runs for a key with no live in-memory session
- **THEN** telebrain does not perform a summary turn for that key
- **AND** `sessions.summary` is left unchanged by the close path

##### Example: which close paths summarize

| key | trigger | summary turn |
| --- | --- | --- |
| `(chat, NULL)` | TTL | yes |
| `(chat, NULL)` | `/reset` | yes |
| `(chat, NULL)` | `/agent` | yes |
| `(chat, topic-1)` | TTL | no |
| `(chat, topic-1)` | `/reset` | no |
| `(chat, topic-1)` | `/agent` | yes |

### Requirement: Agent-switch rebuilt sessions receive the stored summary

When `/agent` rebuilds the ACP session for a `(chat_id, thread_id)` and the corresponding `sessions` row has a non-empty `summary`, the system SHALL send that summary to the new session as its own silent `prompt` turn after project/thread system prompts if any. For a main-chat key the injection SHALL occur after briefing and long-term memory injection. The injection turn SHALL NOT be relayed to the user as a chat message. An empty or NULL `summary` SHALL skip the extra injection turn. Topic sessions opened by TTL replacement or `/reset` SHALL NOT gain summary injection from this requirement.

#### Scenario: Topic switch injects summary after system prompts

- **WHEN** `/agent` opens a new underlying ACP session for a topic key
- **AND** `sessions.summary` for that key is non-empty
- **THEN** after system prompts, telebrain prompts the new session with that summary text
- **AND** that injection turn is not relayed to the user as a chat message
- **AND** briefing and long-term memory injection are not sent for that topic key

#### Scenario: Main-chat switch injects summary after briefing and memories

- **WHEN** `/agent` opens a new underlying ACP session for a main-chat key
- **AND** `sessions.summary` for that key is non-empty
- **THEN** after system prompts, briefing, and long-term memory injection, telebrain prompts the new session with that summary text

#### Scenario: Empty summary skips injection on agent switch

- **WHEN** `/agent` opens a new underlying ACP session
- **AND** `sessions.summary` is NULL or empty
- **THEN** telebrain does not send an extra summary injection turn

## MODIFIED Requirements

### Requirement: Summary failures do not block close or clear prior summary

If the summary prompt fails, times out, or returns only blank text, the system SHALL leave any existing `sessions.summary` value unchanged, SHALL still close the session, SHALL still reload when the trigger was `/reset`, SHALL still complete the agent switch when the trigger was `/agent`, and SHALL NOT send the user an error dedicated to summarization failure. If the summary turn nonetheless enqueues a `send_message` or `send_file` relay entry for that conversation key, the system SHALL discard that relay entry so it is not shown as the user's next reply and no document from that turn is delivered.

#### Scenario: Failed summary keeps previous value and still closes

- **WHEN** a main-chat summary turn errors or times out during TTL replacement or `/reset`
- **AND** that sessions row already had a non-NULL `summary`
- **THEN** the stored `summary` remains the previous value
- **AND** the session is still closed (and reloaded when the trigger was `/reset`)

#### Scenario: Failed summary on agent switch still switches

- **WHEN** a summary turn errors, times out, or returns only blank text during a successful `/agent` rebuild
- **AND** that sessions row already had a non-NULL `summary`
- **THEN** the stored `summary` remains the previous value
- **AND** the agent switch still completes
- **AND** the user-visible success reply does not depend on summary success

#### Scenario: Accidental send_message during summary is dropped

- **WHEN** the summary turn causes a `send_message` relay entry for that conversation key
- **THEN** that relay entry is discarded before control returns to the user-visible reload, agent-switch, or next prompt path
- **AND** the user does not receive that summary text as a normal bot reply from the summary turn

#### Scenario: Accidental send_file during summary is dropped

- **WHEN** the summary turn causes a `send_file` relay entry for that conversation key
- **THEN** that relay entry is discarded before control returns to the user-visible reload, agent-switch, or next prompt path
- **AND** the user does not receive that file as a document from the summary turn
