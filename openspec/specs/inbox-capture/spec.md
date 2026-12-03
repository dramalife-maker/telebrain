# inbox-capture Specification

## Purpose

TBD - created by archiving change 'user-client-inbox-secretary'. Update Purpose after archive.

## Requirements

### Requirement: Inbox listen lists are separate DM and group whitelists

The system SHALL persist separate whitelist collections for direct-message chats and group chats. Each entry SHALL identify a chat id and MAY include an optional display label that does not participate in listen matching. An empty whitelist for a collection SHALL mean that collection listens to no chats. The system SHALL NOT provide a blacklist-default mode in which empty means listen-all.

#### Scenario: Empty DM whitelist listens to nothing

- **WHEN** the DM whitelist is empty
- **AND** a private message arrives on the user client
- **THEN** the message is not appended to any inbox JSONL

#### Scenario: Whitelisted DM is captured

- **WHEN** chat id `111` is on the DM whitelist
- **AND** a private message arrives in chat `111`
- **THEN** the message is appended to that chat's inbox JSONL

#### Scenario: Group whitelist is independent of DM whitelist

- **WHEN** group `222` is whitelisted but DM whitelist is empty
- **AND** a private message arrives in chat `111`
- **THEN** the private message is not captured
- **AND** eligible messages in group `222` remain capturable


<!-- @trace
source: inbox-whitelist-labels
updated: 2026-09-05
code:
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/config.rs
  - src/telegram_user/receive.rs
  - src/settings/tests.rs
  - src/db/settings.rs
-->

---
### Requirement: Group messages require mention of or reply to the operator

For group chats on the group whitelist, the system SHALL append a message to inbox JSONL only when the message mentions the logged-in user (username or text mention) or replies to a message authored by that user. Direct messages on the DM whitelist SHALL NOT require mention or reply.

#### Scenario: Group @mention is captured

- **WHEN** a whitelisted group message contains an @mention of the logged-in user
- **THEN** the message is appended to that group's inbox JSONL

#### Scenario: Group reply-to-operator is captured

- **WHEN** a whitelisted group message replies to a message previously sent by the logged-in user
- **THEN** the message is appended to that group's inbox JSONL

#### Scenario: Group message without mention or reply is ignored

- **WHEN** a whitelisted group message neither mentions nor replies to the logged-in user
- **THEN** the message is not appended to inbox JSONL


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Per-chat JSONL records inbound and operator outbound traffic

For each whitelisted chat that passes capture rules, the system SHALL maintain one JSONL file per chat id. The file SHALL record inbound messages and outbound messages sent by the logged-in user. Each line SHALL be a JSON object including at least `message_id`, `chat_id`, `thread_id`, `direction` (`in` or `out`), sender identity when available, timestamp, and either text content or media metadata. The `thread_id` field SHALL identify the forum topic when present: a string form of Telegram `message_thread_id` for non-General topics; `null` for direct messages, non-forum groups, and General (omitted or `message_thread_id` = 1), matching the project's existing thread-id normalization. Multiple topics in one forum group SHALL share the same JSONL file and SHALL be distinguished by `thread_id` on each line.

#### Scenario: Inbound text line shape

- **WHEN** an eligible inbound text message is captured
- **THEN** a JSONL line is appended with `direction` = `in`, a non-empty text field, and a `thread_id` field (string or null)

#### Scenario: Forum topic message stores thread_id

- **WHEN** an eligible inbound message arrives in a whitelisted forum group on topic id `42`
- **THEN** the JSONL line has `thread_id` = `"42"`

#### Scenario: DM or General uses null thread_id

- **WHEN** an eligible inbound message arrives in a whitelisted DM or in a forum General topic
- **THEN** the JSONL line has `thread_id` = `null`

#### Scenario: Operator reply is recorded as outbound

- **WHEN** the logged-in user sends a message in a whitelisted chat
- **THEN** a JSONL line is appended with `direction` = `out` for that chat
- **THEN** that line's `thread_id` matches the topic (or null) where the outbound message was sent


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Capture stores chat and topic display names when available

When appending a JSONL line, if the user-client update or peer cache already exposes a display title for the chat (group title, channel title, or DM peer name), the system SHALL store it as `chat_title` on that line. If a forum topic title is available for a non-null `thread_id`, the system SHALL store it as `thread_title`. Missing titles SHALL NOT block capture; those fields SHALL be omitted or null until resolved later.

#### Scenario: Group title written on capture

- **WHEN** an eligible group message is captured
- **AND** the peer title `專案群` is available at capture time
- **THEN** the JSONL line includes `chat_title` = `專案群`

#### Scenario: Missing title still captures the message

- **WHEN** an eligible channel message is captured
- **AND** no chat title is available yet
- **THEN** a JSONL line is still appended
- **THEN** `chat_title` is null or absent


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Media without downloadable understanding stores metadata only

When an eligible message has media and no usable text body beyond an optional caption, the system SHALL still append a JSONL line that records media kind and available metadata such as file name. Capture itself SHALL NOT download media bodies; proactive advice MAY download the photos of the records it analyses as defined by `inbox-advice-images`.

#### Scenario: Photo without caption stores metadata

- **WHEN** an eligible inbound photo message has no caption
- **THEN** a JSONL line is appended describing media kind `photo` (or equivalent)
- **THEN** the line does not require a downloaded file path for analysis

#### Scenario: Caption is stored as text when present

- **WHEN** an eligible inbound media message includes a caption
- **THEN** the JSONL line includes that caption as text in addition to media metadata


<!-- @trace
source: inbox-advice-images
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - docs/design/frontend.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_group.go
  - domain/inbox/advice_photos.go
  - domain/inbox/advice_snapshot.go
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/agent/isolated.go
  - services/agent/isolated_images.go
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_media.go
  - services/inbox/advice_reeval.go
  - services/inbox/discussion.go
  - services/inbox/photo_store.go
  - services/userclient/live.go
  - services/userclient/live_photo.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/inbox/photos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/inbox/photos_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_photo_test.go
  - services/agent/codex/image_test.go
  - services/agent/isolated_images_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/userclient/live_photo_test.go
-->

---
### Requirement: Settings can edit whitelists manually and from recent chats

When the user client is connected, the settings inbox section's `私訊` and `群組` tabs SHALL each list the watched chats of that kind first, followed by the recent dialogs of that kind returned by the user client, each with a checkbox; ticking or unticking a chat SHALL save the whitelists immediately, and a newly ticked dialog SHALL take its title as the display label when a title is available. The search field SHALL first filter the listed chats by name or chat id; when nothing listed in either tab matches, the tabs SHALL search the account's dialogs through `GET /settings/api/inbox/search-dialogs` and list each result in the tab of its kind. When that search also finds nothing, the tab SHALL offer `用 Chat ID 加入`, taking a chat id, a choice of `私訊` or `群組` preset to the kind of the current tab, and an optional display label, and adding the chat to that whitelist with an immediate save. A chat id that is not an integer SHALL be refused in the form without saving. A chat id already on a whitelist SHALL not be added twice.

#### Scenario: Watched chat outside the recent dialogs stays listed first

- **GIVEN** group `-100123` labelled `客戶群` is watched and is not among the recent dialogs
- **WHEN** the operator opens `群組`
- **THEN** `客戶群` is listed first and ticked

#### Scenario: Pick from recent dialogs

- **WHEN** the user client is connected
- **AND** the operator ticks the recent dialog titled `小美` with chat id `42` in `私訊`
- **THEN** chat id `42` is saved on the DM whitelist with label `小美`

#### Scenario: Search reaches beyond the recent dialogs

- **GIVEN** the account has a group `舊同事群` that is not among the recent dialogs
- **WHEN** the operator types `舊同事` in the search field and opens `群組`
- **THEN** `舊同事群` is listed and can be ticked

#### Scenario: Manual chat id when search finds nothing

- **GIVEN** a search for `-100999` finds no dialog and the operator is on `群組`
- **WHEN** the operator chooses `用 Chat ID 加入`, enters `-100999` and confirms with the preset `群組`
- **THEN** `-100999` is saved on the group whitelist and listed ticked

#### Scenario: Invalid chat id

- **WHEN** the operator enters `abc` in `用 Chat ID 加入`
- **THEN** the form shows an error and nothing is saved


<!-- @trace
source: inbox-watch-tabs
updated: 2026-12-03
code:
  - .impeccable/config.json
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
-->

---
### Requirement: Captured raw rows expire by retention policy

The system SHALL delete or otherwise stop retaining raw JSONL rows older than the configured raw retention days. Rows marked `captured` or `dismissed` SHALL be eligible for removal earlier than the raw retention days according to a shorter processed-retention window. Retention day values SHALL be configurable in SQLite-backed settings.

#### Scenario: Old raw row is pruned

- **WHEN** raw retention is 30 days
- **AND** a JSONL row is older than 30 days
- **THEN** a retention pass removes that row from the active JSONL store

#### Scenario: Processed row can prune earlier

- **WHEN** a row is marked `captured` or `dismissed`
- **AND** the processed-retention window has elapsed
- **THEN** a retention pass removes that row before the full raw retention days elapse

<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Capture writes under the brain-relative inbox root

Per-chat JSONL capture SHALL write under the inbox root at `<data_dir>/.brain/inbox`, using `chats/<chat_id>.jsonl` relative to that root.

#### Scenario: Append path is under .brain/inbox/chats

- **WHEN** capture appends a row for a chat
- **THEN** the destination path is under `<data_dir>/.brain/inbox/chats/`

<!-- @trace
source: inbox-under-brain-dir
updated: 2026-09-05
code:
  - src/settings/state.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/inbox/runtime.rs
  - src/main.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/db/store.rs
  - inbox/last_digest_end.utc
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/inbox/summary.rs
  - AGENTS.md
-->

---
### Requirement: Capture is driven by the live user-client receive loop

Inbox JSONL capture for production traffic SHALL be driven by the long-lived user-client receive loop when a valid session exists. Pure capture helpers remain responsible for gating and append; the receive loop SHALL NOT bypass whitelist or group mention-or-reply rules.

#### Scenario: Receive loop respects empty whitelist

- **WHEN** the DM whitelist is empty
- **AND** the receive loop observes a private message
- **THEN** no DM JSONL row is appended

#### Scenario: Receive loop uses existing append path

- **WHEN** an eligible update passes session, whitelist, and group gates
- **THEN** the row is stored via the same per-chat JSONL append contract used by unit-tested capture helpers

<!-- @trace
source: grammers-inbox-receive
updated: 2026-09-05
code:
  - src/inbox/gate.rs
  - src/telegram_user/session_store.rs
  - src/inbox/capture.rs
  - src/db/schema.sql
  - src/settings/page.html
  - src/db/settings.rs
  - src/inbox/digest.rs
  - src/inbox/mod.rs
  - src/settings/tests.rs
  - src/telegram_user/grammers_login.rs
  - src/telegram_user/mod.rs
  - src/inbox/schedule.rs
  - Cargo.toml
  - src/brain.rs
  - src/inbox/candidates.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/db/store.rs
  - src/inbox/confirm.rs
  - src/telegram_user/supervision.rs
  - src/config.rs
  - src/settings/state.rs
  - src/inbox/record.rs
  - src/inbox/names.rs
  - src/inbox/runtime.rs
  - src/settings/handlers.rs
  - src/telegram_user/receive.rs
  - src/inbox/summary.rs
  - src/inbox/whitelist.rs
  - src/main.rs
  - src/inbox/mention.rs
  - src/lib.rs
  - src/telegram_user/auth.rs
  - AGENTS.md
  - src/settings/mod.rs
-->

---
### Requirement: Per-chat JSONL append is idempotent on message identity

When appending an inbox record to a chat JSONL file, the system SHALL treat `(thread_id, message_id)` as the identity key within that chat file. If a line with the same identity already exists in the file (including identities discovered via an in-memory index rebuilt from the file), the system SHALL NOT append another line for that identity. A distinct `message_id`, or the same `message_id` with a different `thread_id`, SHALL still be appended. Hot-path duplicate checks SHALL NOT require a full-file scan on every append after the chat index has been loaded for the current process.

#### Scenario: Retransmitted message is not written twice

- **WHEN** an inbound record with `message_id` `100` and `thread_id` `null` is appended successfully
- **AND** the same identity is presented to append again
- **THEN** the chat JSONL still contains exactly one line for that identity

#### Scenario: Different message ids still append

- **WHEN** records with `message_id` `100` and `message_id` `101` in the same chat and same `thread_id` are appended
- **THEN** the chat JSONL contains two lines

#### Scenario: Same message id in different threads appends separately

- **WHEN** two records share `message_id` `50` but use `thread_id` `"2"` and `thread_id` `"99"`
- **THEN** both lines are present in the chat JSONL

#### Scenario: Restart still respects identities already on disk

- **WHEN** a chat JSONL already contains identity `(null, 100)`
- **AND** the process has no warm in-memory index for that chat
- **AND** append is attempted again for `(null, 100)`
- **THEN** no additional line is written for that identity

##### Example: gap redelivery of one DM

- **GIVEN** chat `998298415` JSONL already has one line for `message_id` `1254314` with `thread_id` null
- **WHEN** catch-up or gap recovery presents the same message again
- **THEN** the file line count for that identity remains 1

<!-- @trace
source: inbox-jsonl-dedup
updated: 2026-09-07
code:
  - src/telegram_user/receive.rs
  - src/inbox/store.rs
-->

---
### Requirement: Dialog search over the whole account

The system SHALL expose `GET /settings/api/inbox/search-dialogs` under the same same-origin check as the other settings APIs, taking a query `q` of 1 to 100 characters after trimming. It SHALL read the account's dialogs page by page, at most 1000 dialogs, and SHALL return `{ "ok": true, "connected": true, "dialogs": [...] }` with at most 50 dialogs whose title contains `q` ignoring case or whose chat id equals `q`, each with `chat_id`, `title` and `is_group` as in `recent-dialogs`. The read dialog list MAY be kept in memory for up to 5 minutes per connection and SHALL be dropped when the account disconnects. A blank or longer `q` SHALL return HTTP 400 with `error`. When the user client is not connected the response SHALL be `{ "ok": true, "connected": false, "dialogs": [] }`. A Telegram error SHALL return HTTP 502 with `error`; a flood wait SHALL state how many seconds to wait.

#### Scenario: Search finds an older group

- **GIVEN** a fake user client whose dialogs, read 100 per page, include `舊同事群` as the 180th dialog
- **WHEN** the panel requests `search-dialogs?q=舊同事`
- **THEN** the response lists `舊同事群`

#### Scenario: Not connected

- **WHEN** the panel requests `search-dialogs?q=x` while the user client is not connected
- **THEN** the response is `connected` false with no dialogs

#### Scenario: Repeated searches reuse the list

- **GIVEN** a search was answered less than 5 minutes ago on the same connection
- **WHEN** the panel searches again with another query
- **THEN** no dialog page is requested from Telegram

<!-- @trace
source: inbox-dialog-search
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/query/search.go
-->