## MODIFIED Requirements

### Requirement: Explicit opt-in with compatible settings persistence

The system SHALL expose inbox.advice_enabled as a boolean defaulting to false, store it as the key `inbox.advice_enabled` of the SQLite table app_settings defaulting to false (a key without a row reads as false), and provide one Inbox settings toggle. Database initialization SHALL create the Advice tables idempotently. A settings save that omits advice_enabled SHALL preserve the stored value. Disabled Advice or an inactive user-client session SHALL prevent both analysis and unsolicited delivery without deleting saved suggestions. Disabling SHALL NOT prevent replies to previously delivered suggestions from resolving their context.

#### Scenario: Existing database remains quiet

- **WHEN** an existing database is opened without the Advice setting or tables
- **THEN** migration succeeds, Advice defaults to disabled, and no Advice analysis or unsolicited delivery occurs
- **AND** opening the same database again succeeds without changing existing Inbox data

#### Scenario: Partial settings save preserves opt-in

- **WHEN** Advice is enabled and a settings payload omits advice_enabled
- **THEN** Advice remains enabled after saving and reloading

#### Scenario: Operator disables Advice

- **WHEN** the operator switches off Advice and applies settings
- **THEN** no new Advice analysis or unsolicited delivery runs
- **AND** saved suggestions remain available for explicit replies
