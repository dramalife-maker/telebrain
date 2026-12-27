# telegram-home-topics Specification

## Purpose

TBD - created by archiving change '01-telegram-home-topics'. Update Purpose after archive.

## Requirements

### Requirement: Five home topics in the owner's private chat

Home topics SHALL be on when `chat.group_id` is a private chat and `getMe` reports `has_topics_enabled`; otherwise they SHALL be off and every message SHALL be sent and handled as without this capability. While they are on, the chat SHALL have one topic of each kind: `coordinator` named `跟協調者聊天`, `summaries` named `群組摘要`, `studio` named `工作室回報`, `todos` named `待辦與提醒` and `inbox` named `收件匣`. When `chat.home_thread_id` is set, that topic SHALL be the topic of kind `coordinator`, and the system SHALL NOT create, rename or replace it.

At start, before the startup hello, the system SHALL create each kind that has no active topic, one after another. Right after creating a topic it SHALL send a silent opening line into it that names what arrives there, and SHALL record the topic as active only when that line was sent. The system SHALL store the chat, the kind and the thread id of each topic, so that a restart creates nothing that exists. A creation that fails SHALL end the creations of this start, SHALL be logged and SHALL NOT fail the start; the start SHALL wait for topics at most 30 seconds.

#### Scenario: First start creates five topics

- **GIVEN** `chat.group_id` is private chat `1001`, `has_topics_enabled` is true and no topic is stored
- **WHEN** telebrain starts
- **THEN** `createForumTopic` is called five times for that chat, each call after the opening line of the topic before it was sent
- **AND** the startup hello arrives in `跟協調者聊天`

#### Scenario: Restart creates nothing

- **GIVEN** five active topics are stored for the home chat
- **WHEN** telebrain starts again
- **THEN** `createForumTopic` is not called

#### Scenario: Home thread is the coordinator topic

- **GIVEN** `chat.home_thread_id` is `42` and no topic is stored
- **WHEN** telebrain starts
- **THEN** four topics are created and the startup hello is sent to topic `42`

#### Scenario: Topics mode is off

- **GIVEN** `getMe` reports `has_topics_enabled` false
- **WHEN** telebrain starts and a studio report arrives
- **THEN** no topic is created and the message is sent to the home chat as before

#### Scenario: Group home is not split

- **GIVEN** `chat.group_id` is a forum group
- **WHEN** telebrain starts
- **THEN** no home topic is created

#### Scenario: Telegram refuses the first creation

- **GIVEN** no topic is stored and `createForumTopic` answers `BOT_TOPIC_WRONG_HOME`
- **WHEN** telebrain starts
- **THEN** `createForumTopic` is called once, the start succeeds and the startup hello arrives in the main chat

---
### Requirement: Messages go to the topic of their kind

While home topics are on, a message that any capability sends to the operator home, to the main conversation, or to a saved home chat and thread SHALL be placed by its kind:

| kind | messages |
| --- | --- |
| `coordinator` | the startup hello, the alert that the user session was lost, the notice that a digest analysis failed, the results of followups, and every message with no other row |
| `summaries` | the group summaries of a digest |
| `studio` | the messages of studio notices |
| `todos` | heartbeat reminders and the daily briefing, the output of schedules that target the home chat without a topic or with `chat.home_thread_id`, the digest confirmation list, tracking reminders and the nudge drafts |
| `inbox` | Advice notifications and their later updates, the messages and answers of an Advice discussion that starts in the console, the notices and the hourly summary of automatic asking (held ones too), coworker questions with their confirmations, and habit proposals |

The answer to a message the owner wrote SHALL go to where the owner wrote it: the same home topic, the current topic of the same kind when that topic was replaced, or the main chat. A message that names another chat, or a topic that is not a home topic, SHALL be sent there unchanged. Placing a message SHALL NOT change the session it belongs to, nor the home chat and thread stored with an Advice. A message that answers an earlier message SHALL still be sent when Telegram cannot find the earlier one in that topic. Whether a message makes a sound SHALL stay as it was, except where a requirement says otherwise.

#### Scenario: Each kind lands in its topic

- **GIVEN** the five topics are active
- **WHEN** a studio report, a heartbeat reminder, an Advice notification and a coworker question are sent
- **THEN** they arrive in `工作室回報`, `待辦與提醒`, `收件匣` and `收件匣`

#### Scenario: Schedule to another chat is unchanged

- **GIVEN** a schedule that targets chat `-100123` topic `7`
- **WHEN** it runs
- **THEN** its message is sent to chat `-100123` topic `7`

#### Scenario: Studio notice delivered while the owner writes

- **GIVEN** a studio report is pending and the owner writes `今天先處理官網` in `跟協調者聊天`
- **WHEN** the turn runs
- **THEN** the message of the report arrives in `工作室回報` and the answer to the owner in `跟協調者聊天`

#### Scenario: Advice stays valid after the split

- **GIVEN** an Advice whose notification was sent before home topics were on
- **WHEN** it is re-evaluated after they are on
- **THEN** it has not expired because of the split, its old notification is edited in place, and a new update message arrives in `收件匣`

---
### Requirement: A topic that cannot be written is replaced

A send into a home topic that Telegram answers with HTTP 400 and `message thread not found`, `TOPIC_DELETED`, `TOPIC_CLOSED` or `TOPIC_ID_INVALID` SHALL retire that topic. The system SHALL then create a new topic of the same kind as at start and send the message into it. After a creation of a kind failed, or the topic it made could not be written, the system SHALL NOT create a topic of that kind again for 6 hours, also across restarts; the next message of that kind after that SHALL try again. Any other error SHALL be handled as before and SHALL NOT retire a topic. Retired thread ids SHALL be kept. A `coordinator` topic given by `chat.home_thread_id` SHALL NOT be replaced.

#### Scenario: Owner deleted a topic

- **GIVEN** the owner deleted `工作室回報` in Telegram
- **WHEN** the next studio notice is sent
- **THEN** a new topic `工作室回報` is created and the notice arrives in it once
- **AND** later studio notices go to the new topic

#### Scenario: Refused creation is not repeated for 6 hours

- **GIVEN** creating `收件匣` was refused at 10:00
- **WHEN** messages of that kind are sent at 10:05, at 15:59 after a restart at 12:00, and at 16:01
- **THEN** `createForumTopic` for `收件匣` is called again only at 16:01

#### Scenario: Network error keeps the topic

- **WHEN** sending into `待辦與提醒` fails because Telegram cannot be reached
- **THEN** the topic stays active, no topic is created and the sender handles the failure as before

---
### Requirement: Messages fall back to the main chat

When a home topic cannot be written and no new topic can be made for the message, the system SHALL send the message to the main chat, the private chat without a topic, with a first line `（「<topic name>」主題暫時送不進去，先送到這裡）`. For a file the line SHALL be put before its caption; for a rich message, and for a text or caption that would exceed the platform limit with that line, the line SHALL be sent as a message of its own right before it; buttons SHALL be kept. A later edit of such a message SHALL keep the line. Such a send SHALL count as sent, for the sender and for any delivery record. It SHALL count as failed only when the main chat refuses it too.

#### Scenario: Notice during an outage

- **GIVEN** `工作室回報` cannot be written and creating a topic is refused
- **WHEN** a studio notice `更新隱私權頁做完了` is sent
- **THEN** the main chat receives one message whose first line is `（「工作室回報」主題暫時送不進去，先送到這裡）` followed by `更新隱私權頁做完了`
- **AND** the notice is recorded as delivered and not sent again

#### Scenario: Long text is not cut for the line

- **GIVEN** `工作室回報` cannot be written and creating a topic is refused
- **WHEN** a studio notice of 4096 characters is sent
- **THEN** the main chat receives the first line as a message of its own and then the whole notice

#### Scenario: Buttons survive the fallback

- **GIVEN** `收件匣` cannot be written and creating a topic is refused
- **WHEN** an Advice notification with buttons is sent
- **THEN** it arrives in the main chat with the first line and the same buttons, and pressing one works

#### Scenario: Answer to a message typed in a dead topic

- **GIVEN** `跟協調者聊天` still delivers what the owner types but refuses every message of the bot, and creating a topic is refused
- **WHEN** the owner writes `官網做到哪？` there
- **THEN** the answer arrives in the main chat with the first line

---
### Requirement: Writing in any home topic is the main conversation

While home topics are on, the main conversation SHALL be the main chat, the five home topics and the retired ones. A message of an allowed user in any of them SHALL be handled, also when the topic allowlist of the chat does not list the topic, and SHALL go to the one session of the main conversation, whose key SHALL stay the home chat with `chat.home_thread_id` or no thread. Turning home topics on or off SHALL NOT close that session. Messages written in two home topics at the same time SHALL be answered one after the other. Slash commands written in a home topic SHALL act on the main conversation. Topics the owner opened SHALL keep sessions of their own.

#### Scenario: Owner answers under a report

- **GIVEN** `工作室回報` holds the report of task `#40`
- **WHEN** the owner writes `那件標完成了嗎？` in that topic
- **THEN** the coordinator that also answers in `跟協調者聊天` handles it, with the same history, and answers in `工作室回報`

#### Scenario: Handover from a home topic

- **WHEN** the owner writes `交給整理工作室` in `待辦與提醒`
- **THEN** the message has an `H-` id and the coordinator can hand it to a studio

#### Scenario: Conversation survives the upgrade

- **GIVEN** the main conversation has a live or resumable session with no thread
- **WHEN** telebrain starts with home topics on for the first time and the owner writes in `跟協調者聊天`
- **THEN** that session answers, and no new session is opened because of the topic

#### Scenario: A topic the owner opened stays separate

- **GIVEN** the owner opened topic `88` in Telegram
- **WHEN** the owner writes there
- **THEN** the session of topic `88` answers and the message has no `H-` id

---
### Requirement: Group summaries are sent after a digest

While home topics are on, after a digest recorded its result the system SHALL send the content summaries that run wrote for group topics to `群組摘要`: a first line `群組摘要 <MM-DD> <HH:mm>–<HH:mm>` in Taiwan time, then for each `(chat_id, thread_id)` pair with at least one summary line a line `【<chat title>】`, or `【<chat title>／<topic title>】` for a forum topic, and its lines each after `・`. Titles and lines SHALL be the sanitized ones of the summary file, sent as plain text and without sound. A text longer than the platform limit SHALL be split into several messages between two pairs. When no pair has a line nothing SHALL be sent. No AI turn SHALL be run for it, and the text SHALL NOT be given to the main session. A send that fails SHALL be logged and not repeated, and SHALL NOT fail the digest. While home topics are off nothing SHALL be sent.

#### Scenario: Two groups in one message

- **GIVEN** a digest of `2026-12-26` 08:00 to 12:30 wrote `logo 定稿` for group `設計群` and `週五開會` for group `客戶群`
- **WHEN** the digest has recorded its result
- **THEN** `群組摘要` receives one silent message with `群組摘要 12-26 08:00–12:30`, `【設計群】`, `・logo 定稿`, `【客戶群】` and `・週五開會`

#### Scenario: Nothing to say

- **GIVEN** every group topic of the window has `（無）` under `## 其他動態`
- **WHEN** the digest has recorded its result
- **THEN** no message is sent to `群組摘要`

#### Scenario: Digest that fails to record sends nothing

- **WHEN** storing the result of a digest fails
- **THEN** no summary message is sent for that run, and the run that later succeeds for the window sends it once
