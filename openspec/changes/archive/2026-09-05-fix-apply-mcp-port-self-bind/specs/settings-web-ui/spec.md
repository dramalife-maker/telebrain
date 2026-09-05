## MODIFIED Requirements

### Requirement: Apply and restart runtime in-process

The settings API SHALL provide an apply endpoint that reloads the saved config and rebuilds the full runtime inside the same process: the existing shutdown sequence runs first, then the app is rebuilt with the new config. If the rebuild fails, the process SHALL stay alive in setup mode and report the error summary to the settings page. Configuration edited externally while running SHALL NOT take effect for non-agent settings until the next apply. Changes to the SQLite `agents` table SHALL take effect on the next ACP session open or force-rebuild for the affected agent name without requiring apply-and-restart, as specified by `agent-config-at-session`.

When apply runs while the process is already serving the full runtime on the configured MCP listen address, the preflight that checks whether the saved MCP port can be bound SHALL treat that same listen address as held by this process: if the saved `mcp.port` equals the port this process is still serving for the apply HTTP response, preflight SHALL NOT fail solely because that port cannot be bound a second time. If the saved port differs, preflight SHALL still require the new port to be free for bind. Setup-mode apply (no formal MCP listener held by this process for that port) SHALL continue to require a successful bind probe of the saved port.

#### Scenario: Apply from setup mode

- **GIVEN** the application is in setup mode after a port conflict
- **WHEN** the user fixes the port, saves, and applies
- **THEN** the full runtime starts in the same process and the settings page moves to the configured MCP port

#### Scenario: Apply failure stays in setup mode

- **GIVEN** the application is in setup mode
- **WHEN** apply is requested but the runtime fails to start with the saved config
- **THEN** the process remains alive in setup mode and the settings page displays the failure summary

#### Scenario: External non-agent edits ignored until apply

- **GIVEN** the application is running normally
- **WHEN** non-agent configuration (for example MCP port or chat allowlist) is edited externally without an apply request
- **THEN** runtime behavior for those settings continues with the previously applied config

#### Scenario: External agents table edit applies on next session open

- **GIVEN** the application is running normally
- **WHEN** an `agents` table row is updated externally without an apply request
- **AND** the system later opens or force-rebuilds an ACP session for that agent name
- **THEN** that session uses the updated row without an apply-and-restart

#### Scenario: Apply while still listening on the same MCP port succeeds preflight bind check

- **GIVEN** the application is running normally and listening on MCP port `P`
- **AND** the saved config still uses MCP port `P`
- **WHEN** the operator requests apply-and-restart
- **THEN** preflight does not fail with a port-in-use error solely because this process still holds `P` for the apply response
- **AND** after a successful apply the runtime rebuilds in-process

#### Scenario: Apply to a different occupied MCP port still fails

- **GIVEN** the application is running normally and listening on MCP port `P`
- **AND** the saved config uses a different port `Q` that is bound by another process
- **WHEN** the operator requests apply-and-restart
- **THEN** preflight fails with a port-in-use error for `Q`
