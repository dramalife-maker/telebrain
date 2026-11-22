# go-sync-decouple Specification

## Purpose

Requires the Go reimplementation's todo sync service to run whenever the database and settings are available, independent of the Telegram configuration, as in the Rust implementation.

## Requirements

### Requirement: Todo sync runs without Telegram

The Go implementation SHALL start the todo sync service whenever the database and settings are loaded, including when no Telegram bot is configured, SHALL schedule its first run and interval as the Rust implementation does, SHALL restart it with the new settings when settings are applied, and SHALL stop it through the shared shutdown path. A manual sync trigger SHALL work whenever the sync service is running.

#### Scenario: Manual sync without Telegram

- **GIVEN** settings with an enabled connector and no Telegram bot token
- **WHEN** `POST /api/todo-sync/run` is called
- **THEN** the sync runs and the request does not fail with service unavailable

#### Scenario: Settings re-applied

- **WHEN** settings are applied while the sync service is running
- **THEN** the sync service stops and starts again with the new settings, without running two loops at once
