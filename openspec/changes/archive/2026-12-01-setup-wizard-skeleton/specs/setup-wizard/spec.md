## ADDED Requirements

### Requirement: Setup wizard steps and resume

When `GET /settings/api/config` returns `source` `template`, the console SHALL open the setup wizard, showing one step at a time with a step bar above it, in order: AI Provider selection (the brain selection step), bot token, chat detection, save and start, inbox (skippable), completion. The step bar SHALL list only the steps that are available; until the inbox step exists, save and start SHALL lead directly to the completion view. Leaving the AI Provider step with a provider that is not installed SHALL ask for confirmation, stating that the brain cannot answer after start until it is installed; confirming SHALL continue and cancelling SHALL stay on the step. The bot token step SHALL check the token format as it is typed. The chat detection step SHALL use `POST /settings/api/setup/detect` and SHALL offer manual entry of the admin id and home group id; choosing a private chat SHALL fill the admin id and leave the home group id empty, and choosing a group SHALL fill both. Save and start SHALL submit a full configuration with template defaults for unspecified fields and an `allowed` map with exactly one entry keyed by the home group id (the admin id when the home group id is empty) whose `user_ids` contain the admin id with `require_mention` false, then apply it without a confirmation dialog; before storing anything, setup mode SHALL verify the bot token and home chat of the configuration to be saved (getMe and the startup preflight) and, when that fails, SHALL store nothing, stay in setup mode, and the wizard SHALL show the reason on the save and start step, also after a reload; after a successful apply the wizard SHALL follow a changed port to its new URL and stay on the save and start step showing progress until the status API reports that startup has completed (every component started and the greeting sent), a field separate from `mode`. When the service cannot be reached after the apply, the step SHALL tell the operator to check the tray message or the log. The wizard SHALL remember completed steps and non-secret fields in the browser in storage that survives a change of setup-mode port (for example a cookie on the loopback host, since setup mode uses a random port) and resume at the first unfinished step; the bot token SHALL NOT be stored in the browser and SHALL be asked again on resume. The wizard SHALL NOT offer a control to leave it for the advanced settings; the full settings page becomes available after the first start. While the wizard is open on a template configuration, the top navigation tabs SHALL be disabled with a note that they become available after setup, and no navigation or `view` URL parameter SHALL take the operator out of the wizard.

#### Scenario: Steps in order

- **WHEN** the wizard opens on a template configuration
- **THEN** it shows only the AI Provider step, and the step bar lists AI Provider, bot token, chat detection and save and start

#### Scenario: Continue with a provider that is not installed

- **GIVEN** the selected AI Provider is not installed
- **WHEN** the operator presses next on the AI Provider step
- **THEN** a confirmation states that the brain cannot answer until installed, and only confirming moves to the bot token step

#### Scenario: Resume after closing

- **GIVEN** the operator selected a provider and detected a group, then closed the page before saving
- **WHEN** the wizard opens again
- **THEN** the provider and chat are kept, the bot token field is empty, and the wizard shows the bot token step

#### Scenario: Private chat as home

- **WHEN** the operator saves with admin id `111` and no home group id
- **THEN** the saved `allowed` map has one entry keyed `111` with `user_ids` `[111]`

### Requirement: Free MCP port on first start

When save and start is submitted from the wizard and the configured MCP port cannot be bound on the configured host, the system SHALL choose the first port from 8765 to 8865 that can be bound, store it as the MCP port, and start with it; the completion view SHALL show the console URL with the actual port. When no port in that range is free, the save SHALL be rejected with a message saying so. When the system starts in setup mode because the MCP port is in use, the setup page SHALL name the occupied port and SHALL offer one action that stores the first free port in the same range and applies it.

#### Scenario: Default port is taken

- **GIVEN** port 8765 is in use by another program
- **WHEN** the operator presses save and start
- **THEN** the configuration is stored with port 8766 and the completion view shows `http://127.0.0.1:8766`

#### Scenario: Port conflict in setup mode

- **GIVEN** the stored port is in use at startup
- **WHEN** the setup page opens
- **THEN** it names the occupied port and offers to switch to a free port

### Requirement: Completion view and next steps checklist

After save and start (and the inbox step when it is shown), the wizard SHALL show a completion view with a next-steps checklist. The required item SHALL ask the operator to send a message to the bot in Telegram and SHALL be checked once the brain has delivered at least one reply; when the most recent brain turn failed, the item SHALL show the failure reason and the login instructions of the selected AI Provider. The optional items SHALL be connecting the inbox, registering a project and enabling auto-start on login. Connecting the inbox and registering a project SHALL each offer a control that opens the matching settings; enabling auto-start SHALL show instructions to tick the login auto-start item in the tray icon's menu. Each optional item SHALL be checked from the server state (user client connected with at least one whitelisted chat, at least one registered project, the auto-start value present). The same checklist SHALL appear on the Overview until every item is checked or the operator dismisses it; the dismissal SHALL be remembered in the browser.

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

### Requirement: AI Provider settings section

The settings page SHALL present the installed AI tools as an "AI Provider" section with one tab per provider (`claude-code`, `cursor`, `agy`, `kiro`, `codex`). Each tab SHALL show the provider's installed state from `GET /settings/api/setup/agents`, a re-check control that runs the handshake, its installation instructions only while it is not installed, its login instructions (collapsed when it is installed), its limitations (no untrusted inbox content for `kiro` and `codex`), its model catalog with the behavior of "Model catalog view in Models section", and a control that creates an agent using this provider. The section SHALL be reachable directly from the settings navigation and SHALL replace the separate Models section; stored data and APIs SHALL be unchanged.

#### Scenario: Provider tab shows status and models

- **WHEN** the operator opens the AI Provider section and the `cursor` tab
- **THEN** the tab shows whether cursor is installed, a re-check control, its instructions and its cached models

#### Scenario: Installed provider hides installation steps

- **GIVEN** `claude-code` is installed
- **WHEN** the operator opens its tab
- **THEN** no installation steps are shown and the login instructions are available collapsed

### Requirement: Create an agent from an AI Provider

The create-agent control of an AI Provider tab SHALL open the Agent section with a new, unsaved agent whose provider is that tab's provider and whose name is prefilled with the provider id, or the provider id followed by `-2`, `-3` and so on when that name is taken; the operator MAY edit the name and choose a model, and the agent SHALL be saved through the existing save and apply flow. The control SHALL also be available for a provider that is not installed, with a note that the agent cannot run until the provider is installed. The Agent editor SHALL label the profile field "AI Provider".

#### Scenario: Add a Claude Code agent while the brain uses Codex

- **GIVEN** the brain agent uses `codex` and `claude-code` is now installed
- **WHEN** the operator opens the `claude-code` tab and activates the create-agent control
- **THEN** the Agent section shows a new unsaved agent with provider `claude-code` named `claude-code` (or `claude-code-2` when taken), and the brain agent is unchanged

### Requirement: Brain section chooses an agent

The settings page's brain section SHALL choose the brain from a drop-down of the configured agents and SHALL NOT offer its own provider picker. When the stored brain agent is not among the configured agents, the drop-down SHALL still show it as the selected value, marked as not configured. It SHALL show a hint linking to the AI Provider section for checking installation and creating agents.

#### Scenario: Brain section links to providers

- **WHEN** the operator opens the brain section
- **THEN** the brain is chosen from the agent list and a link opens the AI Provider section

### Requirement: Runtime polling names its update types

Because Telegram keeps the `allowed_updates` of the last `getUpdates` call, and chat detection calls it with `["message"]`, the running bot's long polling SHALL always pass `allowed_updates` containing `message` and `callback_query`.

#### Scenario: Buttons work after detection

- **GIVEN** chat detection ran with `allowed_updates` `["message"]`
- **WHEN** the runtime starts polling
- **THEN** its `getUpdates` requests carry `message` and `callback_query`, and inline button presses are received
