# studio-decisions Specification

## Purpose

TBD - created by archiving change '02-studio-decisions-in-mini-app'. Update Purpose after archive.

## Requirements

### Requirement: Studio decisions are listed and answered by question

A studio decision SHALL be the open question of a task that is `needs_you`, identified by the id of its `asked` event, whatever the source of the task. `GET /api/studio-decisions` SHALL answer every waiting decision, the one asked first at the top, each with its id, the studio's id and name, the task's id and title, the question and the time it was asked. `GET /api/studio-decisions/{id}` SHALL answer one waiting decision with, in addition, its options with descriptions and the task's text and steps. `POST /api/studio-decisions/{id}/answer` SHALL take either `option`, the number of an option counted from 0, or `text` of 1 to 2000 characters, and SHALL have the same effect as pressing that option or sending that text on the task page of a waiting task. In the transaction that stores the answer the system SHALL check that the task still waits on that very question; when it was answered, replaced by a newer question, or its task ended, the read and the answer SHALL fail with 409 and `這項決定已經處理過了` and nothing SHALL change. An id that is no question SHALL answer 404; a body with neither or both of `option` and `text`, or an option that does not exist, SHALL answer 400.

#### Scenario: Decision of a studio's own task is listed

- **GIVEN** task `#13` was opened by an owner message written in studio `W-2` and task `#12` by a coordinator handover, and both have an open question, `#13` first
- **WHEN** `GET /api/studio-decisions` is requested
- **THEN** the answer lists the decision of `#13` and then the one of `#12`

#### Scenario: Answer with an option

- **GIVEN** decision `501` asks `首頁大圖要用哪一張？` with options `店面外觀` and `產品近照`
- **WHEN** `{"option": 1}` is posted to its answer route
- **THEN** the worker receives `[擁有者選了] 產品近照`, the task is `running` and the decision is no longer listed

#### Scenario: Answer in the owner's own words

- **WHEN** `{"text": "用店面外觀，但裁成直的"}` is posted for decision `501`
- **THEN** the worker receives those words as the owner's own and the task is `running`

#### Scenario: Stale page answers an old question

- **GIVEN** decision `501` was answered in the control panel and the same task now waits on decision `507`
- **WHEN** `{"option": 0}` is posted for decision `501`
- **THEN** the answer is 409 with `這項決定已經處理過了`
- **AND** decision `507` still waits

---
### Requirement: One Telegram notice for the waiting studio decisions

While at least one studio decision waits, the operator home SHALL hold one notice for all of them, sent by the system without an AI turn, as a message of kind `studio` (see `telegram-home-topics`). Its first line SHALL be `工作室有 <n> 項決定在等你`, followed by one line per decision with the studio's name and the question, the one asked first at the top, at most 5 lines, and `還有 <m> 項` for the rest; names and questions SHALL be sanitized and sent as plain text. The notice SHALL have no button that answers a question.

When a decision starts to wait and there is no notice, the system SHALL send one, with the usual sound inside the reminder hours (`heartbeat.active_hours`, as in `reminder-delivery`; all day when it is absent) and without sound outside them. While a notice stands, every change of the waiting decisions SHALL edit that same message and SHALL NOT send another. When none waits any more, the notice SHALL be edited to `目前沒有工作室的決定在等你` without a button, and the next decision SHALL get a new notice. When the message can no longer be edited because it is gone, the system SHALL send a new notice without sound. The system SHALL bring the notice in line after a question is asked or answered, after a task is stopped, deleted, resumed or ends, at start, and at each periodic check of the studios, so a send or edit that failed is made up at the next check. The notice SHALL be remembered across restarts. It SHALL NOT be held until the reminder hours, and a notice sent without sound SHALL NOT be repeated with sound when they begin.

When the operator home is a private chat and the Mini App is enabled with a public URL, the notice SHALL have one `web_app` button: `去 Mini App 處理`, opening `<public_url>?open=studio/<id>` when one decision waits, or `去 Mini App 處理（<n> 項）`, opening `<public_url>?open=studio` when several wait. Otherwise it SHALL have no button and end with the line `到控制台的「工作室」處理`.

#### Scenario: First decision

- **GIVEN** no decision waits, home topics are on and the Mini App is enabled with `https://tb.example.com`
- **WHEN** a worker of `W-2` `官網改版` asks `首頁大圖要用哪一張？` as decision `501`
- **THEN** `工作室回報` receives one message with `工作室有 1 項決定在等你` and `官網改版：首頁大圖要用哪一張？`
- **AND** its only button is `去 Mini App 處理`, a `web_app` button to `https://tb.example.com?open=studio/501`

#### Scenario: Decision at night

- **GIVEN** reminder hours `08:00-21:00` and no decision waits
- **WHEN** a worker asks a question at 02:00
- **THEN** the notice is sent at 02:00 with `disable_notification`
- **AND** nothing more is sent at 08:00

#### Scenario: Another decision while one waits

- **GIVEN** the notice of decision `501` stands
- **WHEN** a worker of `W-3` asks a second question
- **THEN** the same message is edited to `工作室有 2 項決定在等你` with both questions and the button `去 Mini App 處理（2 項）` to `https://tb.example.com?open=studio`
- **AND** no message is sent

#### Scenario: Last decision is answered

- **GIVEN** the notice shows one decision
- **WHEN** it is answered in the control panel
- **THEN** the message is edited to `目前沒有工作室的決定在等你` without a button

#### Scenario: Restart interrupts the waiting task

- **GIVEN** the notice shows one decision and telebrain restarts, which interrupts its task
- **WHEN** telebrain has started
- **THEN** the message is edited to `目前沒有工作室的決定在等你`
- **AND** when the owner resumes the task, a new notice is sent with the same decision id

#### Scenario: Owner deleted the notice

- **GIVEN** decision `501` waits and the owner deleted its notice in Telegram
- **WHEN** a second decision starts to wait
- **THEN** one new notice with both is sent without sound

#### Scenario: Mini App is off

- **GIVEN** `miniapp.enabled` is false
- **WHEN** a decision starts to wait
- **THEN** the notice has no button and ends with `到控制台的「工作室」處理`

#### Scenario: Seven decisions

- **WHEN** seven decisions wait
- **THEN** the notice says `工作室有 7 項決定在等你`, lists the five asked first and `還有 2 項`
