# placeholder-live-status Specification

## Purpose

TBD - created by archiving change 'placeholder-live-status'. Update Purpose after archive.

## Requirements

### Requirement: Placeholder shows coarse live status during chat-triggered turns

For every chat-triggered turn that sends a user-visible placeholder message before waiting on `session.prompt()` (including ordinary conversation turns and `/task` topic execution that reuse that flow), the system SHALL update that same placeholder via `edit` with coarse-grained status text driven by ACP activity and idle timers. The system SHALL NOT stream reply drafts or thought body text into the placeholder. The system SHALL NOT include tool titles, paths, or command strings in the status text. Scheduler runs that do not present a user-visible placeholder SHALL be unaffected.

#### Scenario: Thought event updates placeholder to thinking

- **WHEN** a chat-triggered turn has sent the initial placeholder and the session emits an agent thought update
- **THEN** the placeholder text is edited to the thinking status label

##### Example: thinking label

- **GIVEN** placeholder currently shows `…`
- **WHEN** an `AgentThoughtChunk` (or equivalent translated thought event) arrives
- **THEN** placeholder text becomes `思考中…`

#### Scenario: Tool event updates placeholder to tooling

- **WHEN** a chat-triggered turn is waiting on `prompt()` and the session emits a tool-call update
- **THEN** the placeholder text is edited to the tooling status label without naming the tool

##### Example: tooling label

- **GIVEN** any prior status text on the placeholder
- **WHEN** a `ToolCall` update arrives with title `mcp__telebrain__mytodo_add`
- **THEN** placeholder text becomes `執行工具中…` (not a string containing `mytodo_add`)

#### Scenario: Final reply still replaces the same placeholder

- **WHEN** the turn completes and a final reply body is resolved
- **THEN** the system edits the same placeholder message to that final reply (existing reply-channel behavior), not a separate status-only leftover message


<!-- @trace
source: placeholder-live-status
updated: 2026-08-26
code:
  - src/lib.rs
  - examples/acp_smoke.rs
  - src/brain.rs
  - src/sessions.rs
  - src/agents/base.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
-->

---
### Requirement: Idle timers escalate status without cancelling the turn

While a chat-triggered turn is waiting on `prompt()`, the system SHALL track time since the last status-relevant ACP activity (thought or tool events at minimum). After 15 seconds with no such activity, the system SHALL edit the placeholder to the still-working label. After 300 seconds with no such activity, the system SHALL edit the placeholder to the maybe-stuck label. Entering the maybe-stuck label SHALL NOT call `session.cancel()` and SHALL NOT force an error completion by itself. A later thought or tool event SHALL return the placeholder to the corresponding activity label and SHALL reset the idle timers.

#### Scenario: Fifteen seconds idle shows still working

- **WHEN** at least 15 seconds elapse since the last status-relevant activity while the turn is still running
- **THEN** the placeholder text is edited to `仍在處理…`

#### Scenario: Five minutes idle shows maybe stuck without cancel

- **WHEN** at least 300 seconds elapse since the last status-relevant activity while the turn is still running
- **THEN** the placeholder text is edited to `可能卡住，若太久可再傳一則或稍後重試`
- **AND** the session is not cancelled solely because this label was shown

#### Scenario: Activity after idle returns to an activity label

- **WHEN** the placeholder shows `仍在處理…` or the maybe-stuck label and a tool-call update then arrives
- **THEN** the placeholder text is edited to `執行工具中…`
- **AND** idle timing restarts from that activity

##### Example: stuck then tooling

| Prior label | Next event | Next label |
| ----------- | ---------- | ---------- |
| `仍在處理…` | tool call | `執行工具中…` |
| maybe-stuck label | thought | `思考中…` |
| maybe-stuck label | tool call | `執行工具中…` |


<!-- @trace
source: placeholder-live-status
updated: 2026-08-26
code:
  - src/lib.rs
  - examples/acp_smoke.rs
  - src/brain.rs
  - src/sessions.rs
  - src/agents/base.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
-->

---
### Requirement: Status edits are throttled

The system SHALL NOT apply status `edit` calls for the live-status placeholder more often than once per 2 seconds. The system SHALL NOT send an `edit` when the rendered status text is unchanged from the last successfully applied or last attempted identical text. A failed status `edit` SHALL be logged and SHALL NOT abort the in-flight `prompt()`.

#### Scenario: Rapid events do not flood edits

- **WHEN** multiple thought or tool updates arrive within a 2-second window
- **THEN** at most one status `edit` is performed inside that window for the placeholder

#### Scenario: Identical status text is not re-edited

- **WHEN** a new event would render the same status text already shown on the placeholder
- **THEN** the system does not call `edit` solely for that unchanged text

#### Scenario: Status edit failure does not abort the turn

- **WHEN** a live-status `edit` fails with a chat adapter error
- **THEN** the turn continues waiting on `prompt()` and later may still apply a final reply edit

<!-- @trace
source: remove-permission-bypass-toggle
updated: 2026-08-27
code:
  - src/brain.rs
  - src/agents/profiles/claude_code.rs
  - src/agents/profile.rs
  - src/settings/page.html
  - src/db/settings.rs
  - README.md
  - src/agents/profiles/cursor.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
  - src/scheduler.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/commands.rs
  - examples/acp_smoke.rs
  - config.example.yaml
  - src/agents/base.rs
  - src/agents/profiles/kiro.rs
  - src/agents/profiles/codex.rs
  - src/db/store.rs
  - src/permissions.rs
  - src/main.rs
  - src/db/schema.sql
-->