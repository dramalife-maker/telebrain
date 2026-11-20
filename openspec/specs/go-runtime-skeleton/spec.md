# go-runtime-skeleton Specification

## Purpose

Defines the Go reimplementation's project skeleton and startup behavior so it starts, configures and reports status exactly like the Rust implementation, as verified by the contract tests.

## Requirements

### Requirement: Project layout and tooling

The Go implementation SHALL follow `docs/design/go-structure.md`: a Go Workspace with the root module and a `pkg` module, a cobra entry in `main.go`, Wire-based assembly in `cmd/server`, and the layered directories it lists. The `Makefile` SHALL provide `init`, `linter`, `build`, `wire` and `test` targets, and `make linter` SHALL run golangci-lint with the repository `.golangci.yml`. Code SHALL follow the `golang-style-guide` conventions. The Rust sources SHALL remain in the branch unchanged.

#### Scenario: Tooling runs

- **WHEN** `make build`, `make wire`, `make linter` and `make test` run on a clean checkout of the branch
- **THEN** each succeeds and `make build` produces the telebrain executable


<!-- @trace
source: go-skeleton
updated: 2026-11-20
code:
  - .golangci.yml
  - Makefile
  - application/settings/command/save_config.go
  - application/settings/query/get_config.go
  - cmd/rdbms/command.go
  - cmd/rdbms/migrate.go
  - cmd/rdbms/schema.sql
  - cmd/server/cmd.go
  - cmd/server/wire.go
  - controllers/middleware/same_origin.go
  - controllers/settings/controller.go
  - controllers/status/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - domain/settings/config.go
  - environment/environment.go
  - go.mod
  - go.work
  - main.go
  - pkg/error/code.go
  - pkg/rdbms/open.go
  - routers/console.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
-->

---
### Requirement: Command line and database compatibility

The executable SHALL accept `--console <db>` to run in the foreground using the SQLite file at `<db>`, creating it when missing. It SHALL open the database with a pure Go SQLite driver through GORM and SHALL create or upgrade the same tables and columns as the Rust implementation's schema, so that a database created by the Rust implementation opens without error and keeps its data.

#### Scenario: Rust database opens

- **GIVEN** a database file created and configured by the Rust executable
- **WHEN** the Go executable starts with `--console` and that file
- **THEN** it starts without a schema error and `GET /settings/api/config` returns the saved settings with the token masked


<!-- @trace
source: go-skeleton
updated: 2026-11-20
code:
  - .golangci.yml
  - Makefile
  - application/settings/command/save_config.go
  - application/settings/query/get_config.go
  - cmd/rdbms/command.go
  - cmd/rdbms/migrate.go
  - cmd/rdbms/schema.sql
  - cmd/server/cmd.go
  - cmd/server/wire.go
  - controllers/middleware/same_origin.go
  - controllers/settings/controller.go
  - controllers/status/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - domain/settings/config.go
  - environment/environment.go
  - go.mod
  - go.work
  - main.go
  - pkg/error/code.go
  - pkg/rdbms/open.go
  - routers/console.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
-->

---
### Requirement: Setup mode and settings API

When the database has no complete settings, the executable SHALL serve the settings API on a free port of `127.0.0.1` and SHALL write `http://127.0.0.1:<port>/?view=settings` to its output. It SHALL provide `GET /settings/api/config`, `PUT /settings/api/config` and `POST /settings/api/apply` with the same request and response shapes as the Rust implementation, including `source` equal to `template` before saving and `store` after saving, and the bot token returned masked. A successful apply SHALL switch to running mode.

#### Scenario: Empty database reaches running

- **WHEN** the contract test `Test_Startup_ReachesRunning_FromEmptyDatabase` runs against the Go executable
- **THEN** it passes


<!-- @trace
source: go-skeleton
updated: 2026-11-20
code:
  - .golangci.yml
  - Makefile
  - application/settings/command/save_config.go
  - application/settings/query/get_config.go
  - cmd/rdbms/command.go
  - cmd/rdbms/migrate.go
  - cmd/rdbms/schema.sql
  - cmd/server/cmd.go
  - cmd/server/wire.go
  - controllers/middleware/same_origin.go
  - controllers/settings/controller.go
  - controllers/status/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - domain/settings/config.go
  - environment/environment.go
  - go.mod
  - go.work
  - main.go
  - pkg/error/code.go
  - pkg/rdbms/open.go
  - routers/console.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
-->

---
### Requirement: Running mode status and Telegram connection

In running mode the executable SHALL listen on `127.0.0.1` at the configured `mcp.port` and SHALL serve `GET /api/status` with `ok`, `mode` equal to `running`, a non-empty `version` and `uptime_seconds`. It SHALL validate the bot token with `getMe` and keep a polling loop for updates, using `TELEBRAIN_TELEGRAM_API_URL` as the Bot API base when set and rejecting a non-http(s) value at startup with an error naming the variable. Several instances with different databases and ports SHALL run at the same time without interfering.

#### Scenario: Isolated instances

- **WHEN** the contract test `Test_Instances_AreIsolated_RunningTogether` runs against the Go executable
- **THEN** it passes


<!-- @trace
source: go-skeleton
updated: 2026-11-20
code:
  - .golangci.yml
  - Makefile
  - application/settings/command/save_config.go
  - application/settings/query/get_config.go
  - cmd/rdbms/command.go
  - cmd/rdbms/migrate.go
  - cmd/rdbms/schema.sql
  - cmd/server/cmd.go
  - cmd/server/wire.go
  - controllers/middleware/same_origin.go
  - controllers/settings/controller.go
  - controllers/status/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - domain/settings/config.go
  - environment/environment.go
  - go.mod
  - go.work
  - main.go
  - pkg/error/code.go
  - pkg/rdbms/open.go
  - routers/console.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
-->

---
### Requirement: Same-origin and loopback guard

Every route SHALL apply the same same-origin and loopback Host checks as the Rust implementation's settings router.

#### Scenario: Host guard contract

- **WHEN** the contract tests `Test_HostGuard_RejectsRequest_ForeignHost_Table` and `Test_HostGuard_AcceptsRequest_LoopbackHost_Table` run against the Go executable
- **THEN** both pass

<!-- @trace
source: go-skeleton
updated: 2026-11-20
code:
  - .golangci.yml
  - Makefile
  - application/settings/command/save_config.go
  - application/settings/query/get_config.go
  - cmd/rdbms/command.go
  - cmd/rdbms/migrate.go
  - cmd/rdbms/schema.sql
  - cmd/server/cmd.go
  - cmd/server/wire.go
  - controllers/middleware/same_origin.go
  - controllers/settings/controller.go
  - controllers/status/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - domain/settings/config.go
  - environment/environment.go
  - go.mod
  - go.work
  - main.go
  - pkg/error/code.go
  - pkg/rdbms/open.go
  - routers/console.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
-->