# go-db-hardening Specification

## Purpose

Defines correctness requirements for the Go reimplementation's SQLite connection settings, migration runner and existing migrations, so that a copied Rust database can be upgraded and used safely.

## Requirements

### Requirement: Migrated time columns are readable

Every time column that the Go implementation reads through `models.Time` SHALL be converted by a migration to the `+08:00` text format before Go reads it. `projects.created_at` values written by the Rust implementation without an offset SHALL be treated as UTC and converted.

#### Scenario: Legacy project rows load

- **GIVEN** a database copied from the Rust implementation with a project whose `created_at` is `2026-08-01 03:00:00`
- **WHEN** the migrations run and `GET /api/projects` is called
- **THEN** the project is returned with `created_at` equal to `2026-08-01 11:00:00+08:00`

---
### Requirement: Failed migrations can be retried

The migration runner SHALL execute each version's `Up` and record the version in the same transaction. When `Up` fails, the transaction SHALL roll back, no version record SHALL remain, and the next run SHALL retry that version.

#### Scenario: Failure leaves no dirty record

- **GIVEN** a migration whose `Up` returns an error
- **WHEN** the runner runs, the error is fixed, and the runner runs again
- **THEN** the first run returns the error without leaving a record, and the second run applies the version

---
### Requirement: Concurrent writers wait instead of failing

Database connections SHALL begin write transactions immediately (`_txlock=immediate`), SHALL use `synchronous=NORMAL` with WAL, `foreign_keys` on and a busy timeout, and the pool SHALL be limited to a small number of open connections. A transaction that reads before writing SHALL wait for a concurrent writer within the busy timeout instead of failing with `SQLITE_BUSY`.

#### Scenario: Read-then-write under concurrency

- **WHEN** several goroutines concurrently run transactions that read a row and then update it
- **THEN** every transaction succeeds without a `database is locked` error

---
### Requirement: Session rebuild tolerates orphan projects

The sessions rebuild migration SHALL set `project_id` to NULL when it references a project that no longer exists, and SHALL keep every other session field.

#### Scenario: Orphan project reference

- **GIVEN** a session row whose `project_id` refers to a deleted project
- **WHEN** the sessions rebuild migration runs
- **THEN** it succeeds, the row is kept, and its `project_id` is NULL

---
### Requirement: Settings load is a consistent snapshot

Loading settings SHALL read all settings tables within one transaction, so that a concurrent save is observed either entirely or not at all.

#### Scenario: Load during save

- **WHEN** settings are saved concurrently with repeated loads
- **THEN** no load returns application settings from one save combined with allowed chats from another
