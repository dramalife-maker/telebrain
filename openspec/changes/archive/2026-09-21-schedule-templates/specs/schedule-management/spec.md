## MODIFIED Requirements

### Requirement: Schedule record fields and validation

A schedule SHALL be stored with the fields `id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, message_thread_id, sphere, project_id, agent_type, agent_model, template_id, created_at`. `kind` SHALL be either `static` or `agent`. `sphere` SHALL be either `personal` or `work`. When `kind` is `static`, `agent_type`, `agent_model`, and `project_id` SHALL be `NULL`. When `kind` is `agent`, `agent_type` SHALL be non-`NULL` and SHALL match an entry key in the currently loaded agent catalog (`config.agents`). `template_id` SHALL be `NULL` unless the schedule was created by applying a schedule template, in which case it SHALL hold that template's `id`. `template_id` SHALL NOT be constrained by a foreign key, since the template catalog is compile-time data rather than a database table.

#### Scenario: Creating a static schedule with an agent-only field set

- **WHEN** a caller creates a schedule with `kind=static` and a non-null `agent_type`
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with an unknown agent_type

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` that does not exist in the loaded agent catalog
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with a valid catalog key

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` matching a catalog entry
- **THEN** the system SHALL accept the creation

#### Scenario: Schedule created without a template has a null template_id

- **WHEN** a caller creates a schedule through the existing manual creation path (not via applying a template)
- **THEN** the created schedule's `template_id` SHALL be `NULL`
