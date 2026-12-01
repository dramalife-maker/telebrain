## ADDED Requirements

### Requirement: Inbox wizard step

After save and start, the setup wizard SHALL show a skippable inbox step before the completion view. The step SHALL show instructions of three to five steps for obtaining an API ID and API hash at my.telegram.org with a link to the official page, and fields for both values. It SHALL then log in the user account through the existing user-client login API: phone number, login code, and the two-step verification password when Telegram asks for it. After a successful login it SHALL list the recent dialogs, private chats and groups separately, and let the operator pick chats to listen to; each picked chat SHALL be added to the matching whitelist with the dialog title as its display label. The step SHALL end with a proactive advice switch that is on by default with a one-line explanation; when the selected brain does not support untrusted inbox content, the switch SHALL be hidden and proactive advice SHALL stay off. Saving the step SHALL change only the inbox whitelists and the proactive advice setting. Skipping SHALL change nothing.

#### Scenario: Login then pick chats

- **GIVEN** the operator entered a valid API ID, API hash, phone number and login code
- **WHEN** the login succeeds
- **THEN** recent dialogs are listed in private and group sections, and the picked chats are saved to the matching whitelists with their titles as labels

#### Scenario: Two-step verification

- **GIVEN** the account has a two-step verification password
- **WHEN** the login code is accepted
- **THEN** the step asks for the password before listing dialogs

#### Scenario: Advice switch for a supported brain

- **GIVEN** the selected brain is `claude-code`
- **WHEN** the step reaches its last screen
- **THEN** the proactive advice switch is shown and on, and saving stores proactive advice enabled

#### Scenario: Advice switch hidden for codex

- **GIVEN** the selected brain is `codex`
- **WHEN** the step reaches its last screen
- **THEN** no proactive advice switch is shown and proactive advice stays off

#### Scenario: Skip changes nothing

- **WHEN** the operator skips the inbox step
- **THEN** the stored settings are unchanged and the completion view opens

### Requirement: Inbox step reachable from settings

The settings page's inbox section SHALL offer a control that opens the inbox wizard step. When the user account is already logged in, the step SHALL start at the chat picking screen with the current whitelists checked.

#### Scenario: Reopen after skipping

- **GIVEN** the operator skipped the inbox step during setup
- **WHEN** the operator opens it from the settings page
- **THEN** it starts at the API ID instructions and completing it saves the whitelists
