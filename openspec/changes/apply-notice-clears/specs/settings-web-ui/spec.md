## ADDED Requirements

### Requirement: Apply notice clears after the service recovers

After an apply request is sent, the settings page SHALL show the apply notice and the reconnect notice until the service reports `running` with `startup_complete` true and `settings_pending_apply` false. It SHALL then remove both notices and show `設定已套用` for about 4 seconds. When the service instead reports `setup` or an error after the apply, the page SHALL replace the apply notice with an error notice and SHALL NOT show `設定已套用`. Only the notices created by that apply SHALL be removed.

#### Scenario: Notice clears after restart

- **GIVEN** the operator applied settings and the apply notice is shown
- **WHEN** the status reports `running`, `startup_complete` true and `settings_pending_apply` false
- **THEN** the apply notice and the reconnect notice are removed and `設定已套用` is shown, then disappears after about 4 seconds

#### Scenario: Recovery fails

- **GIVEN** the operator applied settings and the apply notice is shown
- **WHEN** the status reports `setup`
- **THEN** an error notice replaces the apply notice and `設定已套用` is not shown

#### Scenario: Later notice is kept

- **GIVEN** the apply notice was replaced by a field error notice before the service recovered
- **WHEN** the status reports recovery
- **THEN** the field error notice stays

