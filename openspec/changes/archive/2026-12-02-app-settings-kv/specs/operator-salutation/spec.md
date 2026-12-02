## MODIFIED Requirements

### Requirement: Operator salutation is stored and editable in settings

The system SHALL persist an optional operator salutation string as the setting `brain.operator_salutation` of `app_settings`. A key without a row or a blank-after-trim value SHALL mean no salutation. The Settings Brain section SHALL expose a single-line control bound to `brain.operator_salutation`. Saving an empty field SHALL leave the key without a row. Saving SHALL NOT by itself rebrief an already-open ACP session.

#### Scenario: Empty salutation persists as null

- **WHEN** the operator saves settings with `brain.operator_salutation` empty or whitespace-only
- **THEN** `app_settings` has no row for `brain.operator_salutation`

#### Scenario: Non-empty salutation round-trips

- **WHEN** the operator saves `brain.operator_salutation` as `阿明`
- **AND** settings config is loaded again
- **THEN** `brain.operator_salutation` is `阿明`
