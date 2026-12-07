# advice-send Specification

## Purpose

Experimental, owner-confirmed sending of an Advice reply draft or clarification question from the owner's Telegram personal account.

## Requirements

### Requirement: Advice sending is an opt-in experiment

The setting `features.advice_send` SHALL default to false. While it is false, the console and Mini App SHALL NOT show send or ask buttons and `POST /api/inbox/advice/{id}/send` SHALL answer 403 with `建議一鍵代發未開啟`. The settings page experimental section SHALL offer the switch with the explanation that messages are sent from the owner's account after confirmation.

#### Scenario: Disabled by default

- **GIVEN** fresh settings
- **WHEN** the owner opens an Advice detail with a reply draft and questions
- **THEN** no `送出` or `代問` button is shown
- **AND** posting to the send API answers 403


<!-- @trace
source: advice-send
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - application/inbox/query/advice_send_feature.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796520000_create_advice_outbound.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakefeed.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/advice_send.go
  - controllers/inbox/controller.go
  - controllers/middleware/send_guard.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice_outbound.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice.go
  - services/inbox/discussion.go
  - services/inbox/feed.go
  - services/userclient/live.go
  - services/userclient/send.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/send.js
  - views/js/inbox/thread.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shared/advice-send.js
  - views/mini/api.js
  - views/mini/inbox.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/send.js
  - views/mini/thread.js
tests:
  - application/inbox/query/advice_send_feature_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/advice_outbound_test.go
  - contract-tests/inbox_advice_send_test.go
  - controllers/inbox/advice_send_test.go
  - controllers/inbox/controller_test.go
  - controllers/middleware/send_guard_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_outbound_test.go
  - database/repository/inbox_advice_send_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/events/tables_test.go
  - services/inbox/advice_outbound_recover_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/inbox/feed_send_test.go
  - services/userclient/send_test.go
-->

---
### Requirement: Send an Advice message from the owner's account

With the feature on, `POST /api/inbox/advice/{id}/send` with `{text, origin_kind, question_index?}` SHALL accept only an Advice that is sent and neither dismissed nor resolved, and text that is non-empty after trimming, at most 4096 characters, and free of `[請填入`; otherwise it SHALL answer 400 without sending. It SHALL send the text through the user client to the Advice source chat (and topic when the source is a topic), replying to the counterpart's latest input message of that Advice when one exists. Every attempt SHALL be recorded in `inbox_advice_outbound` with origin `manual`, the text, destination, reply target, status (`sent` or `failed`), Telegram message id or error, and time. A Telegram flood wait SHALL answer 429 `Telegram 要求暫緩 N 秒再送`, a peer flood SHALL answer 429 `Telegram 暫時限制這個帳號發訊，請稍後再試`, an unavailable user client SHALL answer 503 `個人帳號未連線`, and other failures SHALL answer 502 `送出失敗`; failures SHALL NOT be retried automatically. A successful send SHALL answer `{ok: true, message_id}`. A request repeating an `idempotency_key` already used SHALL return the earlier result without sending again. The console route SHALL reject requests without an `Origin` header equal to the console origin or without the per-launch `X-Telebrain-Send-Token`, which SHALL be handed only to the console page and never to agent prompts or tools. Logs and stored errors SHALL contain error codes, not message text.

#### Scenario: Reply draft is sent as a reply

- **GIVEN** an open Advice 215 from chat `業務群` whose latest counterpart input is message 9001
- **WHEN** the send API is called with the draft text
- **THEN** the user client sends that text to `業務群` replying to 9001
- **AND** an outbound row with origin `manual`, status `sent`, and the new message id is stored

#### Scenario: Unfilled placeholder is refused

- **WHEN** the send API is called with text containing `[請填入單價]`
- **THEN** the answer is 400 and nothing is sent

#### Scenario: Flood wait is reported and recorded

- **GIVEN** the user client returns a flood wait of 120 seconds
- **WHEN** the send API is called
- **THEN** the answer is 429 `Telegram 要求暫緩 120 秒再送`
- **AND** an outbound row with status `failed` is stored and no retry happens

#### Scenario: Request without the send token is refused

- **WHEN** the console send route is called with the right body but no `X-Telebrain-Send-Token` (or no `Origin`)
- **THEN** the answer is 403 and nothing is sent

#### Scenario: Repeated request is not sent twice

- **GIVEN** a send with idempotency key `k1` succeeded
- **WHEN** the same request with `k1` arrives again
- **THEN** the earlier result is returned and the user client is not called again

#### Scenario: Dismissed Advice cannot be sent

- **WHEN** the send API is called for a dismissed Advice
- **THEN** the answer is 400 and nothing is sent


<!-- @trace
source: advice-send
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - application/inbox/query/advice_send_feature.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796520000_create_advice_outbound.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakefeed.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/advice_send.go
  - controllers/inbox/controller.go
  - controllers/middleware/send_guard.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice_outbound.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice.go
  - services/inbox/discussion.go
  - services/inbox/feed.go
  - services/userclient/live.go
  - services/userclient/send.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/send.js
  - views/js/inbox/thread.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shared/advice-send.js
  - views/mini/api.js
  - views/mini/inbox.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/send.js
  - views/mini/thread.js
tests:
  - application/inbox/query/advice_send_feature_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/advice_outbound_test.go
  - contract-tests/inbox_advice_send_test.go
  - controllers/inbox/advice_send_test.go
  - controllers/inbox/controller_test.go
  - controllers/middleware/send_guard_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_outbound_test.go
  - database/repository/inbox_advice_send_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/events/tables_test.go
  - services/inbox/advice_outbound_recover_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/inbox/feed_send_test.go
  - services/userclient/send_test.go
-->

---
### Requirement: Confirmation before sending

In the console and the Mini App, the reply draft card SHALL show `送出` and each clarification question SHALL show `代問` while the feature is on. Pressing either SHALL open a confirmation (a dialog on desktop, a bottom sheet on the phone) stating that the message is sent from the owner's account to the named chat (with its chat id) and topic as a reply to the quoted counterpart message, with the text prefilled (the current draft, or the question) and editable; only `確認送出` SHALL call the send API. `送出` SHALL be disabled with a hint while the draft contains `[請填入`, and confirming SHALL be disabled while the edited text contains it. On success the confirmation SHALL close with `已送出` and the discussion SHALL refresh; on failure the error SHALL show in the confirmation with the text kept.

#### Scenario: Owner edits and sends a question

- **GIVEN** the feature is on and question 1 reads `需要報價的數量大約多少？`
- **WHEN** the owner presses `代問`, edits the text, and presses `確認送出`
- **THEN** the send API is called once with the edited text and `origin_kind = question`
- **AND** the confirmation closes and the discussion lists the message as `你代發`

#### Scenario: Draft with placeholder cannot be sent

- **GIVEN** the reply draft contains `[請填入單價]`
- **WHEN** the Advice detail is shown
- **THEN** `送出` is disabled and the hint names one unfilled placeholder


<!-- @trace
source: advice-send
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - application/inbox/query/advice_send_feature.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796520000_create_advice_outbound.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakefeed.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/advice_send.go
  - controllers/inbox/controller.go
  - controllers/middleware/send_guard.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice_outbound.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice.go
  - services/inbox/discussion.go
  - services/inbox/feed.go
  - services/userclient/live.go
  - services/userclient/send.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/send.js
  - views/js/inbox/thread.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shared/advice-send.js
  - views/mini/api.js
  - views/mini/inbox.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/send.js
  - views/mini/thread.js
tests:
  - application/inbox/query/advice_send_feature_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/advice_outbound_test.go
  - contract-tests/inbox_advice_send_test.go
  - controllers/inbox/advice_send_test.go
  - controllers/inbox/controller_test.go
  - controllers/middleware/send_guard_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_outbound_test.go
  - database/repository/inbox_advice_send_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/events/tables_test.go
  - services/inbox/advice_outbound_recover_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/inbox/feed_send_test.go
  - services/userclient/send_test.go
-->

---
### Requirement: Sent messages appear in the Advice discussion

`GET /api/inbox/advice/{id}/thread` SHALL include the Advice outbound records with origin, kind, text, status, time, and destination name; the discussion view SHALL merge them by time with the discussion messages, labelled `你代發` for manual and `助理代問` for automatic sends, and show failed records as `未送出：<原因>`. The next discussion turn of the Advice brain SHALL receive the recent sent messages as content the owner already sent.

#### Scenario: Discussion lists a manual send

- **GIVEN** Advice 215 has a manual sent record at 12:10
- **WHEN** the owner opens the discussion
- **THEN** a `你代發` entry with the text and `業務群` appears at 12:10 in time order

<!-- @trace
source: advice-send
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_outbound.go
  - application/inbox/command/advice_thread.go
  - application/inbox/query/advice_send_feature.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796520000_create_advice_outbound.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakefeed.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/advice_send.go
  - controllers/inbox/controller.go
  - controllers/middleware/send_guard.go
  - controllers/miniapp/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice_outbound.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/events/tables.go
  - services/inbox/advice.go
  - services/inbox/discussion.go
  - services/inbox/feed.go
  - services/userclient/live.go
  - services/userclient/send.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/send.js
  - views/js/inbox/thread.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/shared/advice-send.js
  - views/mini/api.js
  - views/mini/inbox.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/send.js
  - views/mini/thread.js
tests:
  - application/inbox/query/advice_send_feature_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/advice_outbound_test.go
  - contract-tests/inbox_advice_send_test.go
  - controllers/inbox/advice_send_test.go
  - controllers/inbox/controller_test.go
  - controllers/middleware/send_guard_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_outbound_test.go
  - database/repository/inbox_advice_send_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/events/tables_test.go
  - services/inbox/advice_outbound_recover_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/inbox/feed_send_test.go
  - services/userclient/send_test.go
-->