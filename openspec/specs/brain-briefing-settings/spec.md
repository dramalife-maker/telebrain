# brain-briefing-settings Specification

## Purpose

TBD - created by archiving change 'sqlite-brain-briefing'. Update Purpose after archive.

## Requirements

### Requirement: Brain briefing template is stored and assembled from settings

The system SHALL load the main-chat brain briefing body from `app_settings.brain_briefing` when that value is non-null and not blank after trimming. When the stored value is null or blank, the system SHALL use a built-in default template that includes the product-required briefing points (including FYR reference semantics, durable memory tool names, and richMessage format guidance). The system SHALL inject the current enabled-agent list into the template: when the template contains the literal placeholder `{{agents}}`, that placeholder SHALL be replaced by the agent list lines; when the placeholder is absent, the system SHALL append the agent list after the template. Saving a new template SHALL NOT resend briefing into an already-open ACP session; only subsequently created or rebuilt sessions SHALL receive the updated briefing.

#### Scenario: Null briefing uses built-in default

- **WHEN** `app_settings.brain_briefing` is NULL
- **AND** a new main-chat brain session is opened
- **THEN** the session receives a briefing derived from the built-in default template with the current enabled agents injected

#### Scenario: Custom template with agents placeholder

- **WHEN** `brain_briefing` is set to text containing `{{agents}}`
- **AND** at least one enabled agent exists
- **AND** a new main-chat session is opened
- **THEN** the briefing contains the custom text with `{{agents}}` replaced by that agent's list lines
- **AND** the literal substring `{{agents}}` does not remain in the sent briefing

#### Scenario: Saving briefing does not rebrief an open session

- **WHEN** a main-chat session is already open
- **AND** an operator updates `brain_briefing` via settings save
- **THEN** the system does not send a new briefing turn to that already-open session solely because of the save

<!-- @trace
source: sqlite-brain-briefing
updated: 2026-09-04
code:
  - src/db/store.rs
  - src/settings/tests.rs
  - src/brain.rs
  - src/db/settings.rs
  - src/config.rs
  - src/db/schema.sql
  - src/settings/page.html
-->