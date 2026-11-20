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

---
### Requirement: Data migrations and seed parity

On every startup and in the `cmd/rdbms` migration command, the Go implementation SHALL apply the same data migrations and seed data as the Rust implementation's database open sequence: it SHALL insert the default `agent_models` rows that the Rust implementation seeds without overwriting existing rows; it SHALL move rows from legacy `inbox_dm_whitelist` and `inbox_group_whitelist` tables into `inbox_whitelist` with kinds `dm` and `group` and then drop the legacy tables; and it SHALL rebuild a `todos` table whose status CHECK constraint does not allow `doing` so that it allows `open`, `doing`, `done` and `cancelled`, preserving every row, in one transaction, skipping the rebuild when `doing` is already allowed. Running these steps repeatedly SHALL leave the data unchanged.

#### Scenario: Default models are seeded once

- **WHEN** the Go executable starts twice on an empty database
- **THEN** `agent_models` contains the same rows as a database created by the Rust executable, without duplicates

#### Scenario: Legacy whitelist is migrated

- **GIVEN** a database with legacy `inbox_dm_whitelist` row 111 and `inbox_group_whitelist` row -100
- **WHEN** the Go executable starts
- **THEN** `inbox_whitelist` contains 111 as `dm` and -100 as `group` and the legacy tables no longer exist

#### Scenario: Old todos constraint is relaxed

- **GIVEN** a database whose `todos` CHECK constraint allows only `open`, `done` and `cancelled` and that holds two todos
- **WHEN** the Go executable starts
- **THEN** a todo can be written with status `doing` and both existing todos are unchanged


<!-- @trace
source: go-data-parity
updated: 2026-11-20
code:
  - cmd/rdbms/data.go
  - cmd/rdbms/migrate.go
  - domain/settings/config.go
  - domain/settings/validate.go
tests:
  - cmd/rdbms/data_migration_test.go
  - controllers/settings/controller_test.go
  - domain/settings/config_test.go
-->

---
### Requirement: Settings save validation parity

`PUT /settings/api/config` in the Go implementation SHALL validate the submitted configuration with the same rules as the Rust implementation's save validation and SHALL respond with the same HTTP status and the same list of field errors when validation fails, without saving.

#### Scenario: Missing required field

- **WHEN** the console submits a configuration without the bot token
- **THEN** the Go executable responds with the same status and field error as the Rust executable and nothing is saved

<!-- @trace
source: go-data-parity
updated: 2026-11-20
code:
  - cmd/rdbms/data.go
  - cmd/rdbms/migrate.go
  - domain/settings/config.go
  - domain/settings/validate.go
tests:
  - cmd/rdbms/data_migration_test.go
  - controllers/settings/controller_test.go
  - domain/settings/config_test.go
-->