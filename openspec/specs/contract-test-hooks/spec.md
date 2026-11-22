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

---
### Requirement: Inbox test feed override

When the environment variable `TELEBRAIN_INBOX_TEST_FEED_URL` is set and non-empty at startup, the inbox receive task SHALL NOT connect to MTProto and SHALL instead long-poll that URL for the operator identity and a sequence of observed messages with the same fields as the internal observed-message shape, and SHALL pass each message through the existing record mapping, whitelist, mention gate and append path. While the feed is in use the inbox SHALL be treated as active without a user-client session file or API credentials, provided the user-client configured flag is true. Features that need a live user client, such as listing recent dialogs or fetching oversized documents, SHALL report that the user client is unavailable. The value SHALL be an `http` or `https` URL; any other value SHALL make startup fail with an error naming `TELEBRAIN_INBOX_TEST_FEED_URL`. When the override is in use, startup SHALL log one warning containing the URL host. The override SHALL NOT be exposed by the settings page or any API and SHALL NOT be stored in the database. When the variable is unset or empty, behavior SHALL be unchanged.

#### Scenario: Fed message reaches the inbox

- **GIVEN** `TELEBRAIN_INBOX_TEST_FEED_URL` points to a fake feed, the inbox is configured, and chat `-100777` is whitelisted
- **WHEN** the feed returns a group message from chat `-100777` with text `明天開會`
- **THEN** the message is appended to that chat's inbox records with the same fields as a message received through MTProto

#### Scenario: Non-whitelisted message is dropped

- **WHEN** the feed returns a message from a chat that is not whitelisted
- **THEN** no inbox record is written for it

#### Scenario: Invalid value fails startup

- **WHEN** `TELEBRAIN_INBOX_TEST_FEED_URL` is `file:///tmp/feed`
- **THEN** startup fails with an error naming `TELEBRAIN_INBOX_TEST_FEED_URL`

#### Scenario: Unset keeps MTProto receive

- **WHEN** `TELEBRAIN_INBOX_TEST_FEED_URL` is not set
- **THEN** inbox receive requires a valid user-client session and connects through MTProto as before

<!-- @trace
source: inbox-test-feed-hook
updated: 2026-11-22
code:
  - contract-tests/README.md
  - src/inbox/gate.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
tests:
  - src/inbox/test_feed.rs
  - src/telegram_user/test_feed.rs
-->