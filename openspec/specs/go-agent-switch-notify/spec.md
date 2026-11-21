# go-agent-switch-notify Specification

## Purpose

Requires the Go reimplementation's `/agent` switch, memory notifications and TTL summaries to behave like the Rust implementation, as verified by the third contract test batch and Go unit tests.

## Requirements

### Requirement: Agent switch parity

The Go implementation SHALL handle `/agent <name>` only for the configured admin, SHALL switch the current chat or topic session to the named enabled agent while keeping its project binding, SHALL reject a missing, unknown or disabled name with the same reply as the Rust implementation without changing the session, and SHALL summarize any live session for that key before closing it so that the rebuilt session receives the stored summary, as the Rust implementation does.

#### Scenario: Agent switch contract tests

- **WHEN** `Test_AgentSwitch_SummarizesAndInjects` and `Test_AgentSwitch_InvalidName_DoesNotMutate` run against the Go executable
- **THEN** they pass

---
### Requirement: Memory notification parity

After a memory is successfully added or updated, through MCP or `/remember`, the Go implementation SHALL silently prompt live main-chat sessions with a notice containing the memory content, with the same text as the Rust implementation: a global memory SHALL notify every live main-chat session, a scoped memory SHALL notify only the live main-chat session whose chat and thread match, topic sessions SHALL NOT be notified, and with a home thread configured only the home SHALL be notified. The notice SHALL NOT be delivered to Telegram as a reply.

#### Scenario: Memory notification contract tests

- **WHEN** `Test_MemoryAdd_GlobalNotifiesEveryMainChat`, `Test_MemoryAdd_ScopedNotifiesOnlyMatchingSession`, `Test_MemoryAdd_HomeThreadOnly_WhenConfigured`, `Test_MemoryUpdate_NotifiesLiveMainChat` and `Test_MemoryUpdate_RespectsMainChatAndHome` run against the Go executable
- **THEN** they pass

---
### Requirement: TTL summary parity

When a live main-chat session slot has been open longer than `session_reset_after_hours` and the next message triggers its replacement, the Go implementation SHALL ask that session for a summary, SHALL NOT deliver `send_message` calls made during the summary turn, SHALL store a non-empty summary, and SHALL then close the slot and obtain a session for the key as for any slot that is not live: resume the recorded agent session id, and only when resume fails open a new session that receives the briefing, memory list and summary. A non-main-chat key SHALL be replaced without a summary turn and its stored summary SHALL be left unchanged. A failed summary SHALL NOT block the replacement and SHALL NOT clear the previously stored summary.

#### Scenario: Main chat summarizes on TTL

- **GIVEN** a main-chat session opened longer ago than `session_reset_after_hours`, using an injectable clock
- **WHEN** the next message arrives for that key
- **THEN** the fake backend receives the summary prompt before the session is closed, the summary is stored, and the key is resumed with the recorded agent session id
- **AND** when that resume fails, the new session's introduction contains the summary

#### Scenario: Topic does not summarize on TTL

- **GIVEN** an expired session for a non-main-chat key
- **WHEN** the next message arrives for that key
- **THEN** no summary prompt is sent and the stored summary is unchanged
