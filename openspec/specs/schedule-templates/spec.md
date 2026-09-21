# schedule-templates Specification

## Purpose

TBD - created by archiving change 'schedule-templates'. Update Purpose after archive.

## Requirements

### Requirement: Template catalog is compile-time static data

The system SHALL define a schedule template catalog as compile-time Rust data (a constant list of `ScheduleTemplate` values), not as database rows or external files. Each template SHALL carry a manually assigned, permanent `id` (integer) that SHALL NOT be derived from list position and SHALL NOT be reused by a different template once assigned. Each template SHALL describe exactly one `kind='agent'` schedule: `title`, `description`, `schedule_summary` (a human-readable schedule description authored alongside the cron expression), `cron`, `is_recurring`, `sphere`, and `prompt`. The catalog SHALL NOT include agent definitions (the `agents` table) or `app_settings` values.

#### Scenario: Catalog is empty in this delivery

- **WHEN** the template catalog module is compiled with no template entries
- **THEN** the system SHALL treat this as a valid, non-error state (an empty catalog)

#### Scenario: Template id is immutable

- **GIVEN** a template with `id=1` exists in a released version
- **WHEN** a later version reorders the catalog list
- **THEN** the template that previously had `id=1` SHALL still have `id=1`


<!-- @trace
source: schedule-templates
updated: 2026-09-21
code:
  - src/settings/page.html
  - src/lib.rs
  - src/schedule_templates.rs
  - init_headers.txt
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/mcp/tools.rs
  - .tmp_mcp_init.json
  - src/scheduler.rs
  - src/db/schema.sql
  - src/db/userdata.rs
  - init_body.txt
  - src/settings/tests.rs
-->

---
### Requirement: Applying a template creates a schedule

The system SHALL provide an operation to apply a template by `id` that creates one `kind='agent'` schedule row using the template's `cron`, `is_recurring`, `sphere`, and `prompt`, and records the source template via `schedules.template_id`. The created schedule's `chat_id` SHALL be the currently configured `chat.group_id`; `message_thread_id` SHALL be the currently configured `chat.home_thread_id` (including the case where it is unset, which represents the General topic); `agent_type` and `agent_model` SHALL be written as `NULL` so execution falls back to the currently configured `brain.agent`/`brain.model`. `next_run` SHALL be computed from the template's `cron` using the currently configured scheduler timezone.

#### Scenario: Applying a valid, unapplied template

- **WHEN** a caller applies a template whose `id` exists in the catalog and has no existing schedule with a matching `template_id`
- **THEN** the system SHALL create a new schedule with `template_id` set to that template's `id`
- **AND** the system SHALL return the new schedule's id

#### Scenario: Applying an unknown template id

- **WHEN** a caller applies a template `id` that does not exist in the catalog
- **THEN** the system SHALL reject the request with a not-found error and SHALL NOT create a schedule

#### Scenario: Applying an already-applied template

- **WHEN** a caller applies a template `id` for which an active or done schedule already has a matching `template_id`
- **THEN** the system SHALL reject the request with a conflict error and SHALL NOT create a duplicate schedule

#### Scenario: Applying a template whose one-time cron has already passed

- **WHEN** a caller applies a non-recurring template whose `cron` expression resolves to a time in the past
- **THEN** the system SHALL reject the request with a validation error and SHALL NOT create a schedule

#### Scenario: Home thread unset resolves to the General topic

- **GIVEN** the currently configured `chat.home_thread_id` is unset
- **WHEN** a caller applies a template
- **THEN** the created schedule's `message_thread_id` SHALL be `NULL`, representing the General topic


<!-- @trace
source: schedule-templates
updated: 2026-09-21
code:
  - src/settings/page.html
  - src/lib.rs
  - src/schedule_templates.rs
  - init_headers.txt
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/mcp/tools.rs
  - .tmp_mcp_init.json
  - src/scheduler.rs
  - src/db/schema.sql
  - src/db/userdata.rs
  - init_body.txt
  - src/settings/tests.rs
-->

---
### Requirement: Applied status is derived, not tracked separately

The system SHALL determine whether a template has been applied by checking whether any schedule row currently has a matching `template_id`, without maintaining a separate history table or applied-state flag. When the schedule created from a template is deleted, the template SHALL again be reported as not applied.

#### Scenario: Template becomes reapplicable after its schedule is deleted

- **GIVEN** a template has been applied and its resulting schedule was later deleted
- **WHEN** a caller checks or applies that template again
- **THEN** the system SHALL treat it as not yet applied


<!-- @trace
source: schedule-templates
updated: 2026-09-21
code:
  - src/settings/page.html
  - src/lib.rs
  - src/schedule_templates.rs
  - init_headers.txt
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/mcp/tools.rs
  - .tmp_mcp_init.json
  - src/scheduler.rs
  - src/db/schema.sql
  - src/db/userdata.rs
  - init_body.txt
  - src/settings/tests.rs
-->

---
### Requirement: Desktop template browsing tool

The desktop UI SHALL present a template listing (list of title, description, `schedule_summary`, and an expandable/collapsible full `prompt`) with an apply action per template. The apply action SHALL be disabled when the template is currently applied (per the applied-status determination above) and enabled otherwise.

#### Scenario: Empty catalog renders as an empty list

- **WHEN** the desktop UI loads the template listing and the catalog contains no templates
- **THEN** the UI SHALL show an empty-state message rather than an error

#### Scenario: Apply button reflects applied status

- **GIVEN** a template has already been applied
- **WHEN** the desktop UI renders that template's card
- **THEN** the apply action SHALL be disabled

<!-- @trace
source: schedule-templates
updated: 2026-09-21
code:
  - src/settings/page.html
  - src/lib.rs
  - src/schedule_templates.rs
  - init_headers.txt
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/mcp/tools.rs
  - .tmp_mcp_init.json
  - src/scheduler.rs
  - src/db/schema.sql
  - src/db/userdata.rs
  - init_body.txt
  - src/settings/tests.rs
-->