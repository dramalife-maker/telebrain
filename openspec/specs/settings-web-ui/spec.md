# settings-web-ui Specification

## Purpose

TBD - created by archiving change 'add-settings-web-ui'. Update Purpose after archive.

## Requirements

### Requirement: Built-in settings page

The system SHALL serve a single-page settings UI from the built-in HTTP server, embedded in the binary without any frontend build step. When the full runtime is healthy, the settings page and its API SHALL be mounted on the same axum instance as the MCP server under `/settings` and `/settings/api/*`. All settings listeners SHALL bind to 127.0.0.1 only.

#### Scenario: Settings page available in normal mode

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/settings` on the configured MCP host and port in a browser
- **THEN** the settings page loads and can call the settings API on the same origin

#### Scenario: Settings listener never binds externally

- **WHEN** any settings listener starts (normal or setup mode)
- **THEN** it is bound to 127.0.0.1 regardless of the configured MCP host value


<!-- @trace
source: add-settings-web-ui
updated: 2026-08-12
code:
  - src/schedules.rs
  - src/agents/profile.rs
  - examples/mcp_smoke.rs
  - src/lib.rs
  - src/permissions.rs
  - src/agents/profiles/kiro.rs
  - src/commands.rs
  - src/mcp/relay.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/scheduler.rs
  - installer/telebrain.iss
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
  - assets/icon.ico
  - build.rs
  - src/main.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - scripts/package.ps1
  - src/settings/mod.rs
  - src/settings/state.rs
  - src/agents/base.rs
  - src/sessions.rs
  - README.md
  - src/db/userdata.rs
  - src/projects.rs
  - src/settings/tests.rs
  - src/tray/autostart.rs
  - src/cli.rs
  - assets/new.png
  - src/tray/mutex.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/mcp/server.rs
  - src/chat/telegram.rs
  - src/config.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Setup mode on invalid config or port conflict

When the config file is missing or invalid, or the configured MCP port is already in use, the system SHALL start a setup-mode listener on an OS-assigned ephemeral port serving only the settings page and API, without starting the full runtime (no Telegram polling, brain, or scheduler). The actual setup URL SHALL be written to the log, and in tray mode SHALL also be shown in a dialog.

#### Scenario: Port conflict enters setup mode

- **GIVEN** the configured MCP port is bound by another process
- **WHEN** the application starts
- **THEN** a setup-mode listener starts on an ephemeral 127.0.0.1 port, the URL is logged, and the full runtime does not start

#### Scenario: Invalid config enters setup mode

- **GIVEN** the config file fails to parse
- **WHEN** the application starts
- **THEN** the application enters setup mode and the settings page shows the parse error summary

#### Scenario: Normal startup unchanged

- **GIVEN** a valid config and a free MCP port
- **WHEN** the application starts
- **THEN** the full runtime starts and no setup-mode listener is created


<!-- @trace
source: add-settings-web-ui
updated: 2026-08-12
code:
  - src/schedules.rs
  - src/agents/profile.rs
  - examples/mcp_smoke.rs
  - src/lib.rs
  - src/permissions.rs
  - src/agents/profiles/kiro.rs
  - src/commands.rs
  - src/mcp/relay.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/scheduler.rs
  - installer/telebrain.iss
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
  - assets/icon.ico
  - build.rs
  - src/main.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - scripts/package.ps1
  - src/settings/mod.rs
  - src/settings/state.rs
  - src/agents/base.rs
  - src/sessions.rs
  - README.md
  - src/db/userdata.rs
  - src/projects.rs
  - src/settings/tests.rs
  - src/tray/autostart.rs
  - src/cli.rs
  - assets/new.png
  - src/tray/mutex.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/mcp/server.rs
  - src/chat/telegram.rs
  - src/config.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Config read and write with validation

The settings API SHALL return the current configuration with secret fields (Telegram bot token) masked by a fixed placeholder instead of plaintext. Saving SHALL validate required fields, value ranges, and port availability, and SHALL write back to the config file only when validation passes, creating a `config.yaml.bak` backup of the previous file first. A secret field received with the mask placeholder SHALL retain its existing value.

#### Scenario: Secrets masked on read

- **WHEN** the settings page requests the current config
- **THEN** the Telegram token field contains the mask placeholder, not the plaintext token

#### Scenario: Save with validation failure

- **WHEN** the user saves a config whose port is already in use
- **THEN** the API responds with per-field errors naming the unavailable port and the config file is not modified

#### Scenario: Masked secret preserved on save

- **GIVEN** the config already contains a Telegram token
- **WHEN** the user saves changes to other fields while the token field still shows the mask placeholder
- **THEN** the written config retains the original token value

#### Scenario: Backup created before write

- **WHEN** a save passes validation
- **THEN** the previous config file is copied to `config.yaml.bak` before the new content is written


<!-- @trace
source: add-settings-web-ui
updated: 2026-08-12
code:
  - src/schedules.rs
  - src/agents/profile.rs
  - examples/mcp_smoke.rs
  - src/lib.rs
  - src/permissions.rs
  - src/agents/profiles/kiro.rs
  - src/commands.rs
  - src/mcp/relay.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/scheduler.rs
  - installer/telebrain.iss
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
  - assets/icon.ico
  - build.rs
  - src/main.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - scripts/package.ps1
  - src/settings/mod.rs
  - src/settings/state.rs
  - src/agents/base.rs
  - src/sessions.rs
  - README.md
  - src/db/userdata.rs
  - src/projects.rs
  - src/settings/tests.rs
  - src/tray/autostart.rs
  - src/cli.rs
  - assets/new.png
  - src/tray/mutex.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/mcp/server.rs
  - src/chat/telegram.rs
  - src/config.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Port availability check endpoint

The settings API SHALL provide an endpoint that checks whether a given host and port can be bound, so the settings page can validate the port field as the user edits it.

#### Scenario: Check a free port

- **WHEN** the page queries the check endpoint with a free host and port
- **THEN** the API reports the port as available

#### Scenario: Check an occupied port

- **WHEN** the page queries the check endpoint with a port bound by another process
- **THEN** the API reports the port as unavailable


<!-- @trace
source: add-settings-web-ui
updated: 2026-08-12
code:
  - src/schedules.rs
  - src/agents/profile.rs
  - examples/mcp_smoke.rs
  - src/lib.rs
  - src/permissions.rs
  - src/agents/profiles/kiro.rs
  - src/commands.rs
  - src/mcp/relay.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/scheduler.rs
  - installer/telebrain.iss
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
  - assets/icon.ico
  - build.rs
  - src/main.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - scripts/package.ps1
  - src/settings/mod.rs
  - src/settings/state.rs
  - src/agents/base.rs
  - src/sessions.rs
  - README.md
  - src/db/userdata.rs
  - src/projects.rs
  - src/settings/tests.rs
  - src/tray/autostart.rs
  - src/cli.rs
  - assets/new.png
  - src/tray/mutex.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/mcp/server.rs
  - src/chat/telegram.rs
  - src/config.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Apply and restart runtime in-process

The settings API SHALL provide an apply endpoint that reloads the saved config and rebuilds the full runtime inside the same process: the existing shutdown sequence runs first, then the app is rebuilt with the new config. If the rebuild fails, the process SHALL stay alive in setup mode and report the error summary to the settings page. Configuration edited externally while running SHALL NOT take effect until the next apply.

#### Scenario: Apply from setup mode

- **GIVEN** the application is in setup mode after a port conflict
- **WHEN** the user fixes the port, saves, and applies
- **THEN** the full runtime starts in the same process and the settings page moves to the configured MCP port

#### Scenario: Apply failure stays in setup mode

- **GIVEN** the application is in setup mode
- **WHEN** apply is requested but the runtime fails to start with the saved config
- **THEN** the process remains alive in setup mode and the settings page displays the failure summary

#### Scenario: External edits ignored until apply

- **GIVEN** the application is running normally
- **WHEN** the config file is edited externally without an apply request
- **THEN** runtime behavior continues with the previously applied config

<!-- @trace
source: add-settings-web-ui
updated: 2026-08-12
code:
  - src/schedules.rs
  - src/agents/profile.rs
  - examples/mcp_smoke.rs
  - src/lib.rs
  - src/permissions.rs
  - src/agents/profiles/kiro.rs
  - src/commands.rs
  - src/mcp/relay.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/scheduler.rs
  - installer/telebrain.iss
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
  - assets/icon.ico
  - build.rs
  - src/main.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - scripts/package.ps1
  - src/settings/mod.rs
  - src/settings/state.rs
  - src/agents/base.rs
  - src/sessions.rs
  - README.md
  - src/db/userdata.rs
  - src/projects.rs
  - src/settings/tests.rs
  - src/tray/autostart.rs
  - src/cli.rs
  - assets/new.png
  - src/tray/mutex.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/mcp/server.rs
  - src/chat/telegram.rs
  - src/config.rs
  - src/agents/profiles/mod.rs
-->