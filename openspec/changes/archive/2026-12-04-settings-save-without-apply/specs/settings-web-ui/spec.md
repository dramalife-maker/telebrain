## MODIFIED Requirements

### Requirement: Settings save bar and pending notice

While there are unsaved edits or saved changes that are not applied, the page SHALL show a bottom bar with the number of changed fields, `放棄`, `儲存` and `儲存並套用`. `儲存` SHALL save every group without sending the apply request and without a confirmation dialog, and the bar SHALL then show that saved changes take effect after a restart. `儲存並套用` SHALL open a confirmation dialog that states the restart, the handling of new Telegram messages and the 60-second wait for running work, and SHALL save every group and then send the apply request only after confirmation. When there are no unsaved edits and only saved changes are pending, `儲存` SHALL be hidden and the apply button SHALL read `套用`, opening the same confirmation dialog. `放棄` SHALL restore every field to the saved value and close open edits. While `settings_pending_apply` is true, the bar SHALL say that saved changes take effect after a restart, naming the saved groups when this tab recorded them.

#### Scenario: Count changes across groups

- **WHEN** the operator changes one field in Chat and one in System
- **THEN** the bar shows 2 changes that are not applied

#### Scenario: Pending bar after reload

- **GIVEN** settings were saved and not applied
- **WHEN** the operator reloads the page
- **THEN** the bar is shown without group names

#### Scenario: Cancel apply

- **WHEN** the operator opens `儲存並套用` and cancels the dialog
- **THEN** neither a save nor an apply request is sent

#### Scenario: Save without restart

- **WHEN** the operator changes an agent's 擅長 and chooses `儲存`
- **THEN** a save request is sent, no apply request is sent, no dialog opens, and the bar shows the saved change as pending with the apply button reading `套用`

#### Scenario: Apply pending changes later

- **GIVEN** settings were saved with `儲存` and not applied
- **WHEN** the operator chooses `套用` and confirms
- **THEN** the apply request is sent and no save request is sent

