## MODIFIED Requirements

### Requirement: Completion view and next steps checklist

After save and start (and the inbox step when it is shown), the wizard SHALL show a completion view with a next-steps checklist. The required item SHALL ask the operator to send a message to the bot in Telegram and SHALL be checked once the brain has delivered at least one reply; when the most recent brain turn failed, the item SHALL show the failure reason and the login instructions of the selected AI Provider. The optional items SHALL be connecting the inbox, registering a project and enabling auto-start on login. Connecting the inbox and registering a project SHALL each offer a control that opens the matching settings; enabling auto-start SHALL show instructions to tick the login auto-start item in the tray icon's menu. Each optional item SHALL be checked from the server state (user client connected with at least one whitelisted chat, at least one registered project, the auto-start value present). The same checklist SHALL appear on the Overview until every item is checked or the operator dismisses it. The dismissal SHALL be stored on the server as the state row `state.onboarding_checklist_dismissed` of `app_settings`, reported as `dismissed` by `GET /api/onboarding` and set by `POST /api/onboarding/dismiss`; saving, importing or applying settings SHALL NOT change it.

#### Scenario: First reply checks the item

- **GIVEN** the completion view is open
- **WHEN** the brain delivers its first reply in Telegram
- **THEN** the required item becomes checked without reloading

#### Scenario: Brain not logged in

- **GIVEN** the most recent brain turn failed because the agent is not logged in
- **WHEN** the checklist is shown
- **THEN** the required item shows the reason and the selected provider's login instructions

#### Scenario: Auto-start from the tray

- **WHEN** the checklist shows the auto-start item
- **THEN** it explains how to enable auto-start from the tray icon's menu, and the item becomes checked once the auto-start value exists

#### Scenario: Dismissed checklist

- **WHEN** the operator dismisses the checklist on the Overview
- **THEN** it no longer appears there after reloading

#### Scenario: Dismissal is shared across browsers

- **GIVEN** the operator dismissed the checklist in the tray window
- **WHEN** the console is opened in another browser or on another port
- **THEN** the Overview does not show the checklist

#### Scenario: Saving settings keeps the dismissal

- **GIVEN** the checklist was dismissed
- **WHEN** the operator saves the settings page
- **THEN** `GET /api/onboarding` still reports `dismissed` as true
