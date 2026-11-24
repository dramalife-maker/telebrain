# go-remaining-parity Specification

## Purpose

Requires the Go reimplementation to match the Rust implementation for behaviors that depend on a live MTProto connection or the desktop environment and are therefore not covered by the contract tests.

## Requirements

### Requirement: Oversized documents fall back to the user client

When a Bot API document download fails because the file is too big and a connected user client is available, the Go implementation SHALL fetch the same message through MTProto and write the document to the destination path already chosen, as the Rust implementation and `mtproto-document-fallback` specify. Without a connected user client it SHALL keep the existing failure notice.

#### Scenario: Oversized document with a connected user client

- **GIVEN** a fake Bot API that reports the file as too big and a fake user client that returns the document bytes
- **WHEN** an allowed user sends that document
- **THEN** the file is written to the chosen `.brain/temp` path and the agent prompt carries the success notice

---
### Requirement: Advice source labels look up topic names

When an advice source label lacks a topic name, the Go implementation SHALL look it up through the existing user-client connection with the same bound on lookups as the Rust implementation, and SHALL fall back to the existing label when the lookup fails or the user client is unavailable.

#### Scenario: Topic name resolved

- **GIVEN** a fake user client that returns topic name `報價` for a forum thread
- **WHEN** an advice for that thread is delivered without a stored topic name
- **THEN** the source label contains `報價`

---
### Requirement: Group id preflight and browser launch parity

The Go implementation SHALL run the startup `group_id` preflight with the same outcomes as both `group-id-preflight` Requirements, and the tray menu SHALL offer opening the shared settings URL in the system browser as `browser-launch` specifies, with visible messages for a missing URL or a launch failure.

#### Scenario: Non-forum group passes preflight

- **GIVEN** `chat.group_id` is a non-forum group
- **WHEN** telebrain starts
- **THEN** startup continues and the topics-unavailable warning is logged
