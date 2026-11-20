# contract-test-hooks Specification

## Purpose

Provides runtime replacement points so black-box contract tests can run the telebrain binary against fake external services without changing normal behavior.

## Requirements

### Requirement: Telegram Bot API base URL override

When the environment variable `TELEBRAIN_TELEGRAM_API_URL` is set and non-empty at startup, every Telegram Bot API request made by the Telegram adapter, including `getMe`, file downloads, callback answers, message edits and sends, SHALL use that URL as its base instead of the official Bot API URL. The value SHALL be an `http` or `https` URL; any other value SHALL make startup fail with an error naming `TELEBRAIN_TELEGRAM_API_URL`. When the override is in use, startup SHALL log one warning containing the URL host and never the bot token. The override SHALL NOT be exposed by the settings page or any API and SHALL NOT be stored in the database. When the variable is unset or empty, behavior SHALL be unchanged.

#### Scenario: Requests go to the fake Bot API

- **GIVEN** `TELEBRAIN_TELEGRAM_API_URL` is `http://127.0.0.1:18080` and a fake Bot API listens there
- **WHEN** telebrain starts in running mode
- **THEN** the fake receives the startup `getMe` request for the configured token

#### Scenario: Invalid value fails startup

- **WHEN** `TELEBRAIN_TELEGRAM_API_URL` is `ftp://example`
- **THEN** startup fails with an error naming `TELEBRAIN_TELEGRAM_API_URL`

#### Scenario: Unset keeps the official API

- **WHEN** `TELEBRAIN_TELEGRAM_API_URL` is not set
- **THEN** the adapter uses the official Bot API base URL

<!-- @trace
source: telegram-api-url-override
updated: 2026-11-20
code:
  - src/chat/telegram.rs
  - src/main.rs
-->