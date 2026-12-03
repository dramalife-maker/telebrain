# home-thread-picker Specification

## Purpose

Help the operator pick the home topic of the home group from the topics telebrain has seen, instead of typing an id.

## Requirements

### Requirement: Topics of the home group are recorded

When telebrain receives a message in the chat of `chat.group_id` from a user allowed in that chat, it SHALL record the topic of the message: the internal thread id, the topic name when the message carries the topic creation message with a name, and the time it was last seen. A topic SHALL be recorded even when the topic is not in the thread allowlist of the chat; such a message SHALL still not be handled. A message without a topic SHALL record the General conversation. The record SHALL keep at most 50 topics, dropping the least recently seen, SHALL be kept in memory only, and SHALL NOT keep message text or sender details.

#### Scenario: Topic outside the allowlist is recorded

- **GIVEN** `chat.group_id` is `-100` whose allowlist allows only topic `42`
- **WHEN** an allowed user sends a message in topic `99` named `報價`
- **THEN** topic `99` with name `報價` is recorded
- **AND** the message is not handed to the brain

#### Scenario: Other chats are not recorded

- **WHEN** a message arrives in a chat other than `chat.group_id`
- **THEN** nothing is recorded


<!-- @trace
source: home-thread-picker
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/query/list_home_topics.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/hometopics/controller.go
  - docs/design/frontend.md
  - domain/chat/topics.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/service.go
  - services/telegram/allowlist.go
  - services/telegram/client.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/home-topics.js
  - views/js/settings/readfirst.js
tests:
  - controllers/hometopics/controller_test.go
  - domain/chat/topics_test.go
  - services/telegram/dispatcher_topics_test.go
-->

---
### Requirement: Home topic list API

`GET /settings/api/chat/home-threads` SHALL return the recorded topics of the home group, most recently seen first, each with `thread_id`, `name` (null when unknown) and `last_seen_at`, followed by the topics of the home group that have a session record and were not recorded, with `name` and `last_seen_at` null. The General conversation SHALL be represented by `thread_id` null. When `chat.group_id` is not set the response SHALL be an empty list.

#### Scenario: Recorded and session topics

- **GIVEN** topic `99` named `報價` was recorded and the home group has a session record for topic `42`
- **WHEN** the console requests the list
- **THEN** the list is topic `99` with name `報價`, then topic `42` with name null


<!-- @trace
source: home-thread-picker
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/query/list_home_topics.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/hometopics/controller.go
  - docs/design/frontend.md
  - domain/chat/topics.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/service.go
  - services/telegram/allowlist.go
  - services/telegram/client.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/home-topics.js
  - views/js/settings/readfirst.js
tests:
  - controllers/hometopics/controller_test.go
  - domain/chat/topics_test.go
  - services/telegram/dispatcher_topics_test.go
-->

---
### Requirement: Home topic picker dialog

The settings section `聊天` SHALL offer a `選擇` button next to `主場話題 ID`. It SHALL open a dialog titled `選擇主場話題` with a single-choice list of `不使用話題` followed by the topics from the home topic list API, each shown as `<name>（<id>）` when the name is known and `話題 <id>` otherwise; the topic currently in the field SHALL be selected, and SHALL be listed even when the API does not return it. While the dialog is open the list SHALL be fetched again every 2 seconds without losing the selection, and the dialog SHALL show `看不到想要的話題？到那個話題傳一則訊息（或 @bot），清單會自動出現。`. `使用` SHALL put the selected id into the `主場話題 ID` field, or clear it for `不使用話題`, and close the dialog; the value SHALL take effect only after `儲存並套用`. `取消` and Escape SHALL close the dialog without changing the field.

#### Scenario: Pick a detected topic

- **GIVEN** the list returns topic `99` named `報價`
- **WHEN** the operator opens `選擇`, selects `報價（99）` and chooses `使用`
- **THEN** the `主場話題 ID` field shows `99` and nothing is saved yet

#### Scenario: New topic appears while open

- **GIVEN** the dialog is open
- **WHEN** a message arrives in topic `120` named `日報`
- **THEN** `日報（120）` appears in the list within a few seconds and the current selection is kept

#### Scenario: Clear the home topic

- **WHEN** the operator selects `不使用話題` and chooses `使用`
- **THEN** the field is empty

<!-- @trace
source: home-thread-picker
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/query/list_home_topics.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/hometopics/controller.go
  - docs/design/frontend.md
  - domain/chat/topics.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/service.go
  - services/telegram/allowlist.go
  - services/telegram/client.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/home-topics.js
  - views/js/settings/readfirst.js
tests:
  - controllers/hometopics/controller_test.go
  - domain/chat/topics_test.go
  - services/telegram/dispatcher_topics_test.go
-->