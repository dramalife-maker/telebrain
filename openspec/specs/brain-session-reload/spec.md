# brain-session-reload Specification

## Purpose

TBD - created by archiving change 'reload-session-after-permission-change'. Update Purpose after archive.

## Requirements

### Requirement: User can force-reload the brain session via slash command

The system SHALL expose a Telegram slash command `/reload` that forces the resident brain ACP session to close (if open) and open a new session with a fresh briefing. Messages that look like this command MUST be handled on the deterministic command path and MUST NOT be forwarded to the brain as a normal user prompt.

#### Scenario: Reload closes and reopens the brain session

- **WHEN** the allowed user sends `/reload` in an allowed chat
- **THEN** telebrain closes the current brain session if one exists, opens a new brain session, sends the briefing to that new session, and replies to the user with a confirmation that the session was reloaded

##### Example: reload after an existing session

- **GIVEN** a brain session with id `old-1` is already open
- **WHEN** the user sends `/reload`
- **THEN** session `old-1` is closed, a different session id is opened, and the user-visible reply indicates success

#### Scenario: Reload works when no session is open yet

- **WHEN** the user sends `/reload` while the brain has no open session
- **THEN** telebrain opens a new brain session with briefing and replies with a success confirmation

#### Scenario: Reload is not forwarded to the brain prompt

- **WHEN** the user sends `/reload`
- **THEN** the command path handles it and `Brain.handle` is not invoked for that message

#### Scenario: Bot-suffixed command form is accepted

- **WHEN** the user sends `/reload@SomeBot` in a group
- **THEN** telebrain treats it as `/reload` and performs the same reload behavior


<!-- @trace
source: reload-session-after-permission-change
updated: 2026-08-04
code:
  - src/telebrain/projects.py
  - src/telebrain/brain.py
  - src/telebrain/__main__.py
  - README.md
  - src/telebrain/commands.py
tests:
  - tests/test_brain.py
  - tests/test_commands.py
-->

---
### Requirement: Help lists the reload command

The command usage text returned for `/help` and `/start` SHALL include `/reload` and a short description that it reloads the brain session (for example after project permission changes).

#### Scenario: Help mentions reload

- **WHEN** the user sends `/help`
- **THEN** the reply includes `/reload` and indicates it reloads the brain session

<!-- @trace
source: reload-session-after-permission-change
updated: 2026-08-04
code:
  - src/telebrain/projects.py
  - src/telebrain/brain.py
  - src/telebrain/__main__.py
  - README.md
  - src/telebrain/commands.py
tests:
  - tests/test_brain.py
  - tests/test_commands.py
-->