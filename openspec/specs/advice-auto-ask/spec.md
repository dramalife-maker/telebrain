# advice-auto-ask Specification

## Purpose

Experimental automatic clarification: the assistant asks one short question from the owner's account in chats the owner allowed, under strict content checks, limits, and automatic stopping.

## Requirements

### Requirement: Automatic asking is opt-in per feature and per chat

The setting `features.advice_auto_ask` SHALL default to false, and each inbox whitelist entry SHALL carry `allow_auto_ask` defaulting to false. Automatic asking SHALL happen only while the feature is on and only in chats whose entry allows it. The settings page SHALL show the switch with a red warning that messages are sent in the owner's name, and each whitelist row SHALL offer `允許自動詢問`, greyed out while the feature is off.

#### Scenario: Chat not allowed is never asked

- **GIVEN** the feature is on and chat `部門群` has `allow_auto_ask = false`
- **WHEN** an eligible Advice from `部門群` waits more than 10 minutes
- **THEN** nothing is sent


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Eligibility for an automatic question

An Advice SHALL be eligible only when it is sent, not dismissed or resolved, of kind `action`, has never been added to todos and has no memory saved from it (regardless of later re-evaluation; manual sending stays available), has at least one non-blank clarification question that has no recorded non-blank answer, has fewer than 3 automatic sends (counted from outbound rows with origin `auto` and status `sent`), whose latest counterpart message is not marked as from a bot and whose inputs contain no message starting with `（助理代問）`, has not been attempted for its current content fingerprint, its current content is more than 10 minutes old (the later of its send time and its last re-evaluation update), and since then the owner has neither acted on it (dismiss, add to todos, save memo, change kind, adopt or keep a proposal, discussion message, manual send) nor spoken in its source chat other than through automatic sends. At most one Advice SHALL be handled per tick, lowest id first.

#### Scenario: All questions answered, no automatic question

- **GIVEN** an otherwise eligible Advice whose clarification questions all have a recorded answer
- **WHEN** the tick runs
- **THEN** the Advice is not asked

#### Scenario: Owner acted, so no automatic question

- **GIVEN** an Advice whose content is 15 minutes old and the owner sent a discussion message 5 minutes ago
- **WHEN** the tick runs
- **THEN** the Advice is not asked

#### Scenario: Advice added to todos is never auto-asked

- **GIVEN** an Advice added to todos yesterday whose content was re-evaluated 15 minutes ago with new questions
- **WHEN** the tick runs
- **THEN** the Advice is not asked
- **AND** the owner can still send a question manually with `代問`

#### Scenario: Advice with a saved memory is never auto-asked

- **GIVEN** an eligible-looking Advice from which memory 233 was saved
- **WHEN** the tick runs
- **THEN** the Advice is not asked

#### Scenario: Too early

- **GIVEN** an eligible Advice whose content is 9 minutes old
- **WHEN** the tick runs
- **THEN** nothing is sent


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Question is rewritten in isolation and strictly checked

For an eligible Advice the system SHALL first record its current content fingerprint as attempted, then generate one question in a new isolated analysis turn whose prompt contains only that Advice's input snapshot (as untrusted reference data); the prompt SHALL NOT contain the analysis questions, the open suggestion list, memories, or any other chat. The prompt SHALL tell the assistant that `outbound` lines are the owner, whose account the question is sent from and for whom it speaks in the first person, and `inbound` lines are the counterparts it is addressed to; it SHALL tell the assistant that what a counterpart asks the owner to do is the owner's task, so the question asks for what the owner still needs to do it and never asks the counterpart to do it. Of the generated text only the last non-empty line SHALL be checked and sent, so an explanation before the question does not by itself reject it. After NFKC normalisation and trimming the result SHALL pass all checks: 1 to 120 characters; only CJK characters, the full-width punctuation `，、。？！「」（）`, half-width spaces, and at most 20 Latin letters; no run of 3 or more Chinese numerals; exactly one question mark, at the end; and no line break. A result that fails, or a failed generation, SHALL be recorded as an outbound row with origin `auto` and status `rejected` with a reason code, SHALL NOT be sent, and SHALL be notified to the owner immediately once; logs SHALL NOT contain the text.

#### Scenario: Question with a number run is rejected and not retried

- **GIVEN** the generated question is `請問電話 0912345678 方便嗎？`
- **WHEN** the tick runs
- **THEN** nothing is sent, a `rejected` outbound row is stored, and the owner is notified once
- **AND** later ticks do not attempt this Advice again while its content is unchanged

#### Scenario: The owner's side is told apart

- **GIVEN** an Advice whose snapshot has an `inbound` line from Paul asking the owner to remake the mock with the latest version, and `outbound` lines from the owner
- **WHEN** the question prompt is built
- **THEN** the prompt says `outbound` lines are the owner the assistant speaks for and `inbound` lines are the counterparts asked
- **AND** it says a request from a counterpart to the owner is not to be asked back of the counterpart

#### Scenario: Explanation before the question is dropped

- **GIVEN** the generated text is an explanation paragraph, a line `我的提問：`, and a last line `想確認一下，新版要以哪一份規格為準呢？`
- **WHEN** the tick runs
- **THEN** the last line is checked and sent
#### Scenario: New counterpart message allows one more attempt

- **GIVEN** an Advice attempted and rejected for its current content
- **WHEN** a new counterpart message re-evaluates it and its content fingerprint changes, and 10 more minutes pass without owner action
- **THEN** the Advice is attempted again

##### Example: question checks

| rewritten text | result |
| -------------- | ------ |
| 想確認一下，這次需要報價的數量大約多少呢？ | pass |
| 數量多少？交期呢？ | reject (two question marks) |
| 請看 example.com 可以嗎？ | reject (character outside allowlist) |
| ＠Ben 數量多少？ | reject (character outside allowlist) |
| 預算是 500 萬嗎？ | reject (character outside allowlist) |
| 預算是五百萬嗎？ | reject (Chinese numeral run) |
| 想確認數量 | reject (no question mark) |
| 想確認​數量？ (zero-width space) | reject (character outside allowlist) |


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Automatic question is sent with limits

Right before sending the system SHALL re-read `features.advice_auto_ask` and record a `rejected` row with reason `paused` instead of sending when it is off. A passing question SHALL be sent from the owner's account to the Advice source chat (and topic) replying to the counterpart's latest input message, with the text `（助理代問）` followed by the question, recorded as an outbound row with origin `auto` and status `sent`, and SHALL increase the Advice automatic count. Sending SHALL be skipped while any limit is reached: 3 automatic sends per Advice, 50 automatic sends per Taiwan day, 6 per chat in the last 60 minutes, or less than 60 seconds since the previous automatic send.

#### Scenario: Successful automatic question

- **GIVEN** an eligible Advice 215 from `業務群` whose rewrite passes as `想確認一下，這次需要報價的數量大約多少呢？`
- **WHEN** the tick runs
- **THEN** `（助理代問）想確認一下，這次需要報價的數量大約多少呢？` is sent to `業務群` as a reply to the counterpart's latest message
- **AND** Advice 215 shows `已代問 1/3`

#### Scenario: Daily limit stops sending

- **GIVEN** 50 automatic sends already happened today
- **WHEN** another eligible Advice is due
- **THEN** nothing is sent and its content is not marked attempted


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Telegram limits stop the feature

When an automatic send fails with a flood wait or a peer flood, the system SHALL record the failure, set `features.advice_auto_ask` to false through the normal settings save, and notify the owner immediately that automatic asking was paused. Other send failures SHALL be recorded and notified once. No failure SHALL be retried.

#### Scenario: Flood wait pauses automatic asking

- **GIVEN** the user client returns a flood wait
- **WHEN** an automatic question is sent
- **THEN** a `failed` outbound row is stored, `features.advice_auto_ask` becomes false, and the owner receives `自動詢問已暫停`


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Automatic sends are not the owner's own replies

Inbox capture SHALL treat an owner message as an automatic send, not as the owner speaking, when it matches an outbound row with origin `auto` in the same chat by Telegram message id, or, before the id is known, a `pending` automatic row with the same text. Such messages SHALL NOT trigger re-evaluation and SHALL NOT count as owner action.

#### Scenario: Update arriving before the send returns is still recognised

- **GIVEN** an automatic send is pending and Telegram delivers the owner-account update before the send call returns
- **WHEN** capture records the message
- **THEN** it is not treated as the owner speaking and no re-evaluation starts


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Hourly digest and global pause

At each hour in Taiwan time, when automatic sends happened in the previous hour, the system SHALL send one message to the operator home listing each send with chat name, question, Advice id, and count `n/3`, plus today's total `x/50`, with an inline button `暫停自動詢問`. The button SHALL carry a fixed action code without parameters; pressing it SHALL be accepted only when the presser is the owner, SHALL set `features.advice_auto_ask` to false idempotently, and SHALL reply `已暫停自動詢問`. Immediate notices for rejected questions and other send failures SHALL carry the same button. No digest SHALL be sent for an hour without automatic sends.

#### Scenario: Owner pauses from Telegram

- **GIVEN** an hourly digest with the pause button
- **WHEN** the owner presses `暫停自動詢問`
- **THEN** `features.advice_auto_ask` becomes false and the bot replies `已暫停自動詢問`
- **AND** a press from another user changes nothing

#### Scenario: Quiet hour sends no digest

- **WHEN** no automatic send happened in the previous hour
- **THEN** no digest is sent at the hour


<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->

---
### Requirement: Automatic questions are visible on the Advice

`GET /api/inbox` SHALL include each Advice's automatic send count; the console and Mini App SHALL show `已代問 n/3` on Advice with a positive count, and the discussion SHALL list automatic sends as `助理代問` and rejected attempts as `未自動送出：<原因>`.

#### Scenario: Card shows the automatic count

- **GIVEN** Advice 215 has one automatic send
- **WHEN** the owner opens it on the desktop or the phone
- **THEN** the heading shows `已代問 1/3` and the discussion lists the `助理代問` entry

<!-- @trace
source: advice-auto-ask
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/list.go
  - application/settings/command/save_config.go
  - application/settings/command/save_inbox_watch.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796540000_update_auto_ask_columns.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/advice_outbound.go
  - controllers/inbox/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/inbox_advice.go
  - database/models/settings.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - docs/design/go-inbox-db.md
  - domain/inbox/advice.go
  - domain/inbox/advice_autoask.go
  - domain/inbox/advice_autoask_prompt.go
  - domain/inbox/advice_autoask_question.go
  - domain/inbox/advice_autoask_rules.go
  - domain/inbox/advice_outbound.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - go.mod
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/autoask.go
  - services/inbox/capture.go
  - services/inbox/telegram.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
  - views/mini/inbox.js
  - views/mini/mini.css
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - cmd/rdbms/migrate/auto_ask_columns_test.go
  - contract-tests/settings_advice_auto_ask_test.go
  - controllers/inbox/autoask_test.go
  - controllers/inbox/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_advice_autoask_test.go
  - database/repository/settings_test.go
  - domain/inbox/advice_autoask_prompt_test.go
  - domain/inbox/advice_autoask_question_test.go
  - domain/inbox/advice_autoask_rules_test.go
  - domain/settings/registry_test.go
  - services/inbox/autoask_buttons_test.go
  - services/inbox/autoask_capture_test.go
  - services/inbox/autoask_test.go
-->