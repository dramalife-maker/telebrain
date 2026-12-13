# external-ai-lockdown Specification

## Purpose

The external AI lockdown lets the owner pause every active external AI client from Telegram with one command when away from the computer, while restoring access is possible only from the local settings page.

## Requirements

### Requirement: Lockdown command pauses every active external AI

The system SHALL accept `/lockdown` without arguments from the admin and, in one update, set every enabled client to disabled and record the lockdown time on each client it paused; clients already disabled SHALL keep their state and any earlier lockdown time. The reply SHALL state how many clients were paused, or that none were active, or that the lockdown failed with the reason. A slash command from anyone other than the admin SHALL keep being dropped without a reply. `/lockdown` with arguments SHALL answer `用法：/lockdown` and change nothing. `/lockdown` SHALL NOT appear in the `/help` text.

#### Scenario: Lockdown pauses active clients

- **WHEN** clients `claude` (enabled) and `muse` (disabled) exist and the admin sends `/lockdown`
- **THEN** `claude` is disabled with a lockdown time, `muse` keeps no lockdown time, the reply says 1 client was paused, and the next gateway request with `claude`'s token gets 401

#### Scenario: Nothing to pause

- **WHEN** no client is enabled and the admin sends `/lockdown`
- **THEN** the reply says there is no active external AI and nothing changes

#### Scenario: Second lockdown keeps earlier time

- **WHEN** a client was paused by a lockdown at 10:00, another client is enabled at 11:00, and the admin sends `/lockdown` at 12:00
- **THEN** the first client keeps 10:00 and the second records 12:00


<!-- @trace
source: external-ai-lockdown
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/command/manage_clients.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/server/onboarding.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - database/repository/mcp_client.go
  - domain/command/command.go
  - domain/mcpclient/client.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/external-ai.js
tests:
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - contract-tests/lockdown_test.go
  - controllers/mcpclient/controller_test.go
  - database/repository/mcp_client_lockdown_test.go
  - domain/command/lockdown_test.go
  - services/conversation/commands_lockdown_test.go
-->

---
### Requirement: Access is restored only from the settings page

No Telegram command SHALL enable a client. The settings page SHALL show, while any client carries a lockdown time, a banner with the latest lockdown time and the actions "restore" and "dismiss". Restore SHALL enable exactly the clients carrying a lockdown time and clear their marks, and SHALL answer 0 without error when none remain. Dismiss SHALL clear every mark without enabling anyone. Enabling one client manually SHALL clear that client's mark; disabling one SHALL leave marks unchanged. The database SHALL refuse a client that is enabled and carries a lockdown time.

#### Scenario: Restore enables only locked-down clients

- **WHEN** `claude` was paused by lockdown and `muse` was disabled before it, and the owner presses restore
- **THEN** `claude` is enabled without a mark, `muse` stays disabled, and the banner disappears

#### Scenario: Manual enable clears the mark

- **WHEN** the owner enables a locked-down client from its card
- **THEN** that client is enabled and its mark is cleared, and other marked clients keep theirs

#### Scenario: Enabled with a mark is refused

- **WHEN** a raw update sets `enabled = 1` on a marked client without clearing `lockdown_at`
- **THEN** the database refuses the update


<!-- @trace
source: external-ai-lockdown
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/command/manage_clients.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/server/onboarding.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - database/repository/mcp_client.go
  - domain/command/command.go
  - domain/mcpclient/client.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/external-ai.js
tests:
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - contract-tests/lockdown_test.go
  - controllers/mcpclient/controller_test.go
  - database/repository/mcp_client_lockdown_test.go
  - domain/command/lockdown_test.go
  - services/conversation/commands_lockdown_test.go
-->

---
### Requirement: The lockdown command is explained on the settings page

The external AI connections page SHALL show a fixed line saying that sending `/lockdown` in Telegram pauses every external AI at once, and README SHALL describe the command.

#### Scenario: Hint is visible

- **WHEN** the owner opens the external AI connections page
- **THEN** the line mentioning `/lockdown` is shown under the status card

<!-- @trace
source: external-ai-lockdown
updated: 2026-12-13
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/mcpclient/command/manage_clients.go
  - cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/server/onboarding.go
  - cmd/server/wire_gen.go
  - controllers/mcpclient/controller.go
  - controllers/mcpclient/dto/dto.go
  - database/repository/mcp_client.go
  - domain/command/command.go
  - domain/mcpclient/client.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/external-ai.js
tests:
  - cmd/rdbms/migrate/mcp_gateway_tables_test.go
  - contract-tests/lockdown_test.go
  - controllers/mcpclient/controller_test.go
  - database/repository/mcp_client_lockdown_test.go
  - domain/command/lockdown_test.go
  - services/conversation/commands_lockdown_test.go
-->