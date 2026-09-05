# operator-salutation Specification

## Purpose

TBD - created by archiving change 'operator-salutation'. Update Purpose after archive.

## Requirements

### Requirement: Operator salutation is stored and editable in settings

The system SHALL persist an optional operator salutation string in `app_settings.operator_salutation`. A null or blank-after-trim value SHALL mean no salutation. The Settings Brain section SHALL expose a single-line control bound to `brain.operator_salutation`. Saving an empty field SHALL persist NULL. Saving SHALL NOT by itself rebrief an already-open ACP session.

#### Scenario: Empty salutation persists as null

- **WHEN** the operator saves settings with `brain.operator_salutation` empty or whitespace-only
- **THEN** `app_settings.operator_salutation` is NULL

#### Scenario: Non-empty salutation round-trips

- **WHEN** the operator saves `brain.operator_salutation` as `阿明`
- **AND** settings config is loaded again
- **THEN** `brain.operator_salutation` is `阿明`


<!-- @trace
source: operator-salutation
updated: 2026-09-05
code:
  - src/db/settings.rs
  - src/config.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/main.rs
  - src/db/store.rs
-->

---
### Requirement: Startup hello includes salutation only when set

When `brain.operator_salutation` is non-empty after trim, the startup hello body SHALL address the operator with that string. When it is null or blank, the hello body SHALL NOT insert an operator salutation and SHALL keep the no-salutation sentence shape (brain agent name and optional model remain).

#### Scenario: Hello without salutation

- **WHEN** telebrain sends startup hello and `operator_salutation` is null
- **THEN** the hello text does not contain a dedicated operator address token beyond the fixed greeting
- **AND** the hello still names the current brain agent

#### Scenario: Hello with salutation

- **WHEN** `operator_salutation` is `阿明`
- **AND** telebrain sends startup hello
- **THEN** the hello text includes `阿明` as the operator address
- **AND** the hello still names the current brain agent


<!-- @trace
source: operator-salutation
updated: 2026-09-05
code:
  - src/db/settings.rs
  - src/config.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/main.rs
  - src/db/store.rs
-->

---
### Requirement: Brain briefing substitutes the operator placeholder

When assembling the main-chat brain briefing, the system SHALL replace every literal `{{operator}}` in the template with the trimmed salutation string, or with an empty string when salutation is null or blank. When the template does not contain `{{operator}}`, the system SHALL NOT append a salutation sentence solely because a salutation is configured. Agent-list injection rules for `{{agents}}` SHALL remain as specified in `brain-briefing-settings`. The built-in default briefing template SHALL include the `{{operator}}` placeholder in its operator-address guidance.

#### Scenario: Placeholder replaced with salutation

- **WHEN** the briefing template contains `{{operator}}`
- **AND** `operator_salutation` is `阿明`
- **AND** a new main-chat session is opened
- **THEN** the sent briefing contains `阿明` where the placeholder was
- **AND** the literal substring `{{operator}}` does not remain

#### Scenario: Empty salutation clears placeholder

- **WHEN** the briefing template contains `{{operator}}`
- **AND** `operator_salutation` is null
- **AND** a new main-chat session is opened
- **THEN** `{{operator}}` is replaced by an empty string
- **AND** no extra salutation sentence is appended

#### Scenario: No placeholder means no salutation injection

- **WHEN** a custom briefing template has no `{{operator}}`
- **AND** `operator_salutation` is `阿明`
- **AND** a new main-chat session is opened
- **THEN** the sent briefing does not gain an automatic salutation line from this capability

<!-- @trace
source: operator-salutation
updated: 2026-09-05
code:
  - src/db/settings.rs
  - src/config.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/main.rs
  - src/db/store.rs
-->