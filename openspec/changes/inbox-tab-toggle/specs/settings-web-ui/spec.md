## ADDED Requirements

### Requirement: Inbox tab visibility

The settings SHALL include `inbox.show_tab`, a boolean defaulting to true and stored with the other settings. Settings › 收件匣 SHALL show at its top a toggle `在頂端顯示收件匣頁籤`. Saving a change to this toggle SHALL take effect in the console immediately, SHALL NOT require a restart and SHALL NOT mark settings as pending apply. When it is false the top bar SHALL hide the `收件匣` tab together with its pending count; opening the Inbox tool by its URL SHALL still work, and inbox capture, digests, advice and Telegram notices SHALL be unaffected.

#### Scenario: Hide the tab

- **GIVEN** `inbox.show_tab` is true
- **WHEN** the operator turns off `在頂端顯示收件匣頁籤` and chooses `儲存`
- **THEN** the top bar no longer shows `收件匣`, no restart is requested and the settings are not pending apply

#### Scenario: Default shows the tab

- **GIVEN** a configuration that has never set `inbox.show_tab`
- **WHEN** the console loads
- **THEN** the top bar shows `收件匣`

#### Scenario: Inbox still reachable by URL

- **GIVEN** `inbox.show_tab` is false
- **WHEN** the operator opens `/?view=inbox`
- **THEN** the Inbox tool is shown

