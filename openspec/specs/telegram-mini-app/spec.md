# telegram-mini-app Specification

## Purpose

The opt-in Telegram Mini App gateway: a second local-only listener behind a Cloudflare Tunnel, Telegram init-data authentication with in-memory tokens, an allowlisted API, and the bot menu entry.

## Requirements

### Requirement: Mini App listener is opt-in and local

The system SHALL keep settings `miniapp.enabled` (default false), `miniapp.port` (default 8767), and `miniapp.public_url` (default empty). `miniapp.port` SHALL differ from `mcp.port` and lie in 1024–65535; `miniapp.public_url` SHALL be empty or an `https://` URL without query or fragment; enabling SHALL require a public URL, `chat.token`, and `chat.admin_id`. While enabled with valid settings the system SHALL run a second HTTP server bound only to `127.0.0.1:<miniapp.port>` serving the Mini App static files and `/mini/api/*` only; every other path SHALL answer 404. Applying settings SHALL start, restart, or stop that server accordingly, and a failure to start it SHALL NOT stop the rest of the system.

#### Scenario: Disabled by default

- **GIVEN** fresh settings
- **WHEN** telebrain starts
- **THEN** nothing listens on port 8767

#### Scenario: Enabled listener serves only the Mini App

- **GIVEN** `miniapp.enabled = true`, port 8767, public URL `https://tb.example.com`
- **WHEN** `GET http://127.0.0.1:8767/api/settings` is requested
- **THEN** the answer is 404
- **AND** `GET http://127.0.0.1:8767/` serves the Mini App page

#### Scenario: Enabling without a public URL is rejected

- **WHEN** settings are saved with `miniapp.enabled = true` and an empty public URL
- **THEN** the save fails with `啟用手機 Mini App 需要先設定對外網址與 Telegram bot`


<!-- @trace
source: mini-app-gateway
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - controllers/miniapp/controller.go
  - controllers/miniapp/limiter.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/miniapp/initdata.go
  - domain/miniapp/sessions.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - routers/console.go
  - routers/miniapp.go
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/miniapp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/menu.go
  - views/index.html
  - views/js/settings/form.js
  - views/js/settings/miniapp.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/index.html
  - views/mini/placeholder.js
  - views/views.go
tests:
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/miniapp_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/controller_test.go
  - domain/miniapp/initdata_test.go
  - domain/miniapp/sessions_internal_test.go
  - domain/miniapp/sessions_test.go
  - domain/settings/config_test.go
  - domain/settings/miniapp_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - services/telegram/menu_test.go
-->

---
### Requirement: Mini App session from Telegram initData

`POST /mini/api/session` with `{init_data}` SHALL verify the Telegram WebApp init data: the `hash` SHALL equal the HMAC-SHA256 of the data-check string (every field except `hash`, `signature` included, URL-decoded, sorted by key, `key=value` joined by `\n`) keyed by HMAC-SHA256("WebAppData", bot token), compared in constant time; a parse error, duplicate key, missing `hash` or `user`, or non-numeric `user.id` SHALL fail; `auth_date` SHALL be at most 5 minutes old and at most 1 minute in the future; the `user.id` SHALL equal `chat.admin_id`. On success it SHALL return a random token of 32 bytes valid for 1 hour, keeping only its SHA-256 hash, expiry, and the login time in memory (at most 20, oldest dropped). `POST /mini/api/session/refresh` with a valid token SHALL return a new 1-hour token and revoke the old one, unless 8 hours have passed since the login time, in which case it SHALL answer 401. Any failure SHALL answer 401 `驗證失敗` without telling which check failed. All tokens SHALL be dropped when telebrain restarts, when the Mini App is disabled, or when `chat.token` or `chat.admin_id` changes. The Mini App front end SHALL keep the token only in memory, never in a URL or web storage.

#### Scenario: Owner opens the Mini App

- **GIVEN** init data signed with the bot token, `auth_date` one minute ago, and `user.id` equal to `chat.admin_id`
- **WHEN** it is posted to `/mini/api/session`
- **THEN** the answer carries a token and an expiry one hour later

#### Scenario: Tampered init data is refused

- **WHEN** init data whose `user` field was changed after signing is posted
- **THEN** the answer is 401 `驗證失敗`

#### Scenario: Stale init data is refused

- **WHEN** correctly signed init data with `auth_date` 6 minutes ago is posted
- **THEN** the answer is 401 `驗證失敗`

#### Scenario: Refresh extends the session up to eight hours

- **GIVEN** a token from a login 2 hours ago
- **WHEN** it is posted to `/mini/api/session/refresh`
- **THEN** a new token is returned and the old one answers 401
- **WHEN** a token whose login was 8 hours and 1 minute ago is refreshed
- **THEN** the answer is 401

#### Scenario: Another Telegram user is refused

- **WHEN** correctly signed fresh init data for a user other than `chat.admin_id` is posted
- **THEN** the answer is 401 `驗證失敗`

#### Scenario: Token stops working after the bot token changes

- **GIVEN** a valid Mini App token
- **WHEN** `chat.token` is changed and applied
- **THEN** a request with the old token answers 401


<!-- @trace
source: mini-app-gateway
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - controllers/miniapp/controller.go
  - controllers/miniapp/limiter.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/miniapp/initdata.go
  - domain/miniapp/sessions.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - routers/console.go
  - routers/miniapp.go
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/miniapp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/menu.go
  - views/index.html
  - views/js/settings/form.js
  - views/js/settings/miniapp.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/index.html
  - views/mini/placeholder.js
  - views/views.go
tests:
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/miniapp_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/controller_test.go
  - domain/miniapp/initdata_test.go
  - domain/miniapp/sessions_internal_test.go
  - domain/miniapp/sessions_test.go
  - domain/settings/config_test.go
  - domain/settings/miniapp_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - services/telegram/menu_test.go
-->

---
### Requirement: Mini App API is an allowlist behind the token

Every `/mini/api/*` route other than the session route SHALL require `Authorization: Bearer <token>` with a valid unexpired token and answer 401 otherwise. The listener SHALL serve exactly these routes, each with the same handler and behavior as its console `/api/` counterpart: GET `/calendar`, `/todos`, `/todos/completed`, `/todos/:id`, `/todo-types`, `/inbox`, `/inbox/advice/:id`, `/inbox/advice/:id/images/:message_id`, `/inbox/advice/:id/thread`, `/inbox/advice/:id/related`, `/memories`, `/memories/tags`; POST `/todos`, `/inbox/advice/:id/{accept,dismiss,restore,memo,kind,messages,proposal/adopt,proposal/discard,session/reset}`, `/inbox/candidates/:id/{accept,dismiss,restore}`; PATCH `/todos/:id`. API answers SHALL carry `Cache-Control: no-store`; every response SHALL carry `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`; request bodies SHALL be limited to 64KB. Requests whose `Host` differs from the host of `miniapp.public_url` SHALL answer 421. Every 5xx answer body SHALL be replaced by `伺服器錯誤`, the detail going only to the log. The session route SHALL accept at most 10 requests per minute per client address (`CF-Connecting-IP` when present) and 30 per minute in total; `/messages` and `/session/reset` at most 10 per minute per token; other routes at most 120 per minute per token; answering 429 beyond that. Each request SHALL be logged with time, method, path, status, and client address, without bodies, tokens, or init data.

#### Scenario: Allowed route works with a token

- **GIVEN** a valid Mini App token
- **WHEN** `GET /mini/api/todos` is requested with it
- **THEN** the answer equals the console `GET /api/todos` answer

#### Scenario: Missing token is refused

- **WHEN** `GET /mini/api/inbox` is requested without a token
- **THEN** the answer is 401

#### Scenario: Route outside the allowlist does not exist

- **GIVEN** a valid Mini App token
- **WHEN** `POST /mini/api/memories` or `GET /mini/api/settings` is requested with it
- **THEN** the answer is 404

#### Scenario: Wrong host is refused

- **GIVEN** public URL `https://tb.example.com`
- **WHEN** a request arrives with `Host: 127.0.0.1:8767`
- **THEN** the answer is 421

#### Scenario: Internal errors are not exposed

- **WHEN** an allowlisted handler fails with an internal error
- **THEN** the answer body is `伺服器錯誤`

#### Scenario: Session route is rate limited

- **WHEN** an address posts to `/mini/api/session` 11 times within one minute
- **THEN** the eleventh answer is 429


<!-- @trace
source: mini-app-gateway
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - controllers/miniapp/controller.go
  - controllers/miniapp/limiter.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/miniapp/initdata.go
  - domain/miniapp/sessions.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - routers/console.go
  - routers/miniapp.go
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/miniapp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/menu.go
  - views/index.html
  - views/js/settings/form.js
  - views/js/settings/miniapp.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/index.html
  - views/mini/placeholder.js
  - views/views.go
tests:
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/miniapp_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/controller_test.go
  - domain/miniapp/initdata_test.go
  - domain/miniapp/sessions_internal_test.go
  - domain/miniapp/sessions_test.go
  - domain/settings/config_test.go
  - domain/settings/miniapp_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - services/telegram/menu_test.go
-->

---
### Requirement: Telegram menu button opens the Mini App

While the Mini App is enabled with a public URL, the system SHALL set the bot menu button of the owner's private chat to a `web_app` button labelled `miniapp` opening the public URL; when disabled or the URL is cleared it SHALL set that chat's menu button back to default. A failure SHALL be logged and SHALL NOT block saving settings.

#### Scenario: Enabling sets the menu button

- **WHEN** the Mini App is enabled with public URL `https://tb.example.com` and applied
- **THEN** `setChatMenuButton` is called for `chat.admin_id` with a `web_app` button to `https://tb.example.com`

#### Scenario: Disabling restores the default menu button

- **WHEN** the Mini App is disabled and applied
- **THEN** `setChatMenuButton` is called for `chat.admin_id` with type `default`


<!-- @trace
source: mini-app-gateway
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - controllers/miniapp/controller.go
  - controllers/miniapp/limiter.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/miniapp/initdata.go
  - domain/miniapp/sessions.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - routers/console.go
  - routers/miniapp.go
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/miniapp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/menu.go
  - views/index.html
  - views/js/settings/form.js
  - views/js/settings/miniapp.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/index.html
  - views/mini/placeholder.js
  - views/views.go
tests:
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/miniapp_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/controller_test.go
  - domain/miniapp/initdata_test.go
  - domain/miniapp/sessions_internal_test.go
  - domain/miniapp/sessions_test.go
  - domain/settings/config_test.go
  - domain/settings/miniapp_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - services/telegram/menu_test.go
-->

---
### Requirement: Settings page section for the Mini App

The settings page SHALL have a `手機 Mini App` section with the enable switch, port, public URL, the listener state (`未啟用`, running on `127.0.0.1:<port>`, or the start failure), copyable Cloudflare Tunnel setup steps pointing ingress at `http://127.0.0.1:<port>`, and the warning `開啟後可以從網路上存取待辦與收件匣；只有你的 Telegram 帳號能登入。`

#### Scenario: Section shows the running state

- **GIVEN** the Mini App is enabled and listening on 8767
- **WHEN** the owner opens the settings section
- **THEN** it shows running on `127.0.0.1:8767` and the tunnel steps with that port

<!-- @trace
source: mini-app-gateway
updated: 2026-12-06
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/console.go
  - controllers/miniapp/controller.go
  - controllers/miniapp/limiter.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/status/controller.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/miniapp/initdata.go
  - domain/miniapp/sessions.go
  - domain/runtime/runtime.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - routers/console.go
  - routers/miniapp.go
  - scripts/test-views.cjs
  - services/supervisor/menu.go
  - services/supervisor/miniapp.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/menu.go
  - views/index.html
  - views/js/settings/form.js
  - views/js/settings/miniapp.js
  - views/js/settings/readfirst.js
  - views/js/shell/status.js
  - views/js/shell/url.js
  - views/mini/index.html
  - views/mini/placeholder.js
  - views/views.go
tests:
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/miniapp_test.go
  - controllers/miniapp/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/status/controller_test.go
  - domain/miniapp/initdata_test.go
  - domain/miniapp/sessions_internal_test.go
  - domain/miniapp/sessions_test.go
  - domain/settings/config_test.go
  - domain/settings/miniapp_test.go
  - domain/settings/registry_test.go
  - routers/miniapp_test.go
  - services/supervisor/menu_internal_test.go
  - services/supervisor/miniapp_test.go
  - services/telegram/menu_test.go
-->

---
### Requirement: Mini App can send Advice messages

The Mini App listener SHALL additionally serve `POST /mini/api/inbox/advice/:id/send` with the same handler and behavior as the console route, behind the Mini App token, limited to 10 requests per minute per token like the routes that start AI work. The route allowlist test SHALL include it.

#### Scenario: Send route is allowlisted and rate limited

- **GIVEN** a valid Mini App token
- **WHEN** `POST /mini/api/inbox/advice/215/send` is called 11 times within one minute
- **THEN** the first calls reach the send handler and the eleventh answers 429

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
### Requirement: Mini App serves studio decisions

The Mini App listener SHALL additionally serve `GET /mini/api/studio-decisions`, `GET /mini/api/studio-decisions/:id` and `POST /mini/api/studio-decisions/:id/answer`, each with the same handler and behavior as its console `/api/` counterpart, behind the Mini App token and under the limits of the other routes. It SHALL serve no other studio route. The route allowlist test SHALL include the three.

#### Scenario: Decision is answered through the Mini App

- **GIVEN** a valid Mini App token and waiting decision `501`
- **WHEN** `POST /mini/api/studio-decisions/501/answer` is requested with `{"option": 0}`
- **THEN** the decision is answered as through the console route

#### Scenario: Other studio routes do not exist

- **GIVEN** a valid Mini App token
- **WHEN** `GET /mini/api/studios`, `POST /mini/api/studio-tasks/12/messages` or `POST /mini/api/studio-tasks/12/stop` is requested with it
- **THEN** the answer is 404
