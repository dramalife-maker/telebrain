## MODIFIED Requirements

### Requirement: Brain briefing template is stored and assembled from settings

The system SHALL load the main-chat brain briefing body from the setting `brain.briefing` of `app_settings` when that value has a row and is not blank after trimming. When the key has no row or the stored value is blank, the system SHALL use a built-in default template that includes the product-required briefing points (including FYR reference semantics, durable memory tool names, richMessage format guidance, the distinction between `schedule_add` for user-facing timed reminders and `followup_add` for post-handoff non-blocking MCP progress tracking, guidance to end the turn after creating a followup rather than looping status polls in the same turn, and the `{{operator}}` placeholder in operator-address guidance). The system SHALL inject placeholders as follows: every literal `{{operator}}` SHALL be replaced by the trimmed `operator_salutation` or by an empty string when that value is null or blank; when the template contains the literal placeholder `{{agents}}`, that placeholder SHALL be replaced by the agent list lines; when `{{agents}}` is absent, the system SHALL append the agent list after the template. Absence of `{{operator}}` SHALL NOT cause the system to append a salutation sentence. Saving a new template SHALL NOT resend briefing into an already-open ACP session; only subsequently created or rebuilt sessions SHALL receive the updated briefing.

#### Scenario: Null briefing uses built-in default

- **WHEN** `app_settings` has no row for `brain.briefing`
- **AND** a new main-chat brain session is opened
- **THEN** the session receives a briefing derived from the built-in default template with the current enabled agents injected and `{{operator}}` substituted per salutation rules

#### Scenario: Built-in default distinguishes schedule and followup

- **WHEN** `app_settings` has no row for `brain.briefing`
- **AND** a new main-chat brain session is opened
- **THEN** the briefing text names `schedule_add` as the timed-reminder path
- **AND** the briefing text names `followup_add` as the post-handoff progress-tracking path
- **AND** the briefing text tells the brain to end the turn after creating a followup instead of looping status polls in the same turn

#### Scenario: Custom template with agents placeholder

- **WHEN** `brain_briefing` is set to text containing `{{agents}}`
- **AND** at least one enabled agent exists
- **AND** a new main-chat session is opened
- **THEN** the briefing contains the custom text with `{{agents}}` replaced by that agent's list lines
- **AND** the literal substring `{{agents}}` does not remain in the sent briefing

#### Scenario: Custom template with operator placeholder

- **WHEN** `brain_briefing` is set to text containing `{{operator}}`
- **AND** `operator_salutation` is `阿明`
- **AND** a new main-chat session is opened
- **THEN** the briefing contains `阿明` where `{{operator}}` was
- **AND** the literal substring `{{operator}}` does not remain

#### Scenario: Saving briefing does not rebrief an open session

- **WHEN** a main-chat session is already open
- **AND** an operator updates `brain_briefing` via settings save
- **THEN** the system does not send a new briefing turn to that already-open session solely because of the save
