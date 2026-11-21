# go-db-cleanup Specification

## Purpose

Defines the foreign keys, id allocation, time format, constraints, indexes and backup behavior that the Go reimplementation's todo-related tables must satisfy before todo sync is moved to Go.

## Requirements

### Requirement: Todo tables enforce referential integrity

The todo-related tables SHALL declare foreign keys so that deleting a connector sets connector references on types and sync settings to NULL and deletes its sync links and runs, deleting a type sets todos' `type_id` to NULL, and deleting a todo deletes its sync links. The rebuild migration SHALL clean orphans before adding the keys: dangling connector or type references become NULL, sync links whose todo or connector no longer exists are dropped, active links without an external id become inactive, and no todo is deleted.

#### Scenario: Orphans from a Rust database are cleaned

- **GIVEN** a Rust database with a todo whose `type_id` points to a deleted type and a sync link whose connector was deleted
- **WHEN** the migration runs
- **THEN** the todo is kept with `type_id` NULL, the dangling link is removed, and `PRAGMA foreign_key_check` reports nothing

#### Scenario: Deleting a connector cascades

- **WHEN** a connector with sync links and a referencing type is deleted
- **THEN** its sync links and run row are deleted and the type's `connector_id` is NULL

---
### Requirement: Todo ids are never reused

`todos` SHALL use AUTOINCREMENT ids, and rebuilding `todo_types` and `todo_connectors` SHALL keep their previous AUTOINCREMENT high-water marks, so that a new row never receives the id of a deleted row.

#### Scenario: Connector id after rebuild

- **GIVEN** a Rust database whose highest connector id ever issued is 7 while the highest remaining id is 3
- **WHEN** the migration runs and a new connector is created
- **THEN** the new connector's id is greater than 7

---
### Requirement: Todo time and value formats are constrained

Time columns of the rebuilt tables SHALL hold `+08:00` text (or a date-only value for `due_at` and `start_at`), enforced by CHECK constraints; UTC values written by the Rust implementation in `todo_sync_links` and `todo_sync_runs` SHALL be converted. JSON columns SHALL be valid JSON and boolean columns SHALL be 0 or 1. Default times for `todos` and `memories` SHALL produce `+08:00` text. The migration SHALL first report the ids of rows that cannot be converted and stop without changes.

#### Scenario: Sync times are converted

- **GIVEN** a sync link whose `last_push_at` is `2026-08-01 03:00:00`
- **WHEN** the migration runs
- **THEN** `last_push_at` is `2026-08-01 11:00:00+08:00` and the link loads through Go models

---
### Requirement: Database is backed up before migrations

When there are pending migration versions, the runner SHALL write a copy of the database with `VACUUM INTO` before applying them, outside any transaction, and SHALL not apply migrations if the backup fails.

#### Scenario: Backup before applying

- **GIVEN** a database with one pending version
- **WHEN** the runner runs
- **THEN** a backup file named after the database and version exists before the version is applied
