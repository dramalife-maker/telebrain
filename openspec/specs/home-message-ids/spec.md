# home-message-ids Specification

## Purpose

TBD - created by archiving change 'coordinator-studio-tools'. Update Purpose after archive.

## Requirements

### Requirement: Owner messages in the main conversation get ids

The system SHALL store every message that the owner (`chat.admin_id`) writes in the main conversation (the chat of `chat.group_id`, in its home topic when one is set; while home topics are on, that chat without a topic, its home topics and its retired home topics; no other allowed group or topic) and that reaches the brain, and give it an id shown with prefix `H-`. A message SHALL be stored only when it is not a slash command, is not forwarded and has text or an attachment. The stored record SHALL hold the chat, the thread of the main conversation's key (none for the general conversation), whichever home topic the message was written in, the platform message id, the text the owner wrote (at most 4096 characters), the name and kind of each attachment without its file, and the time the platform says it was sent (the time it arrived when the platform says none). An album SHALL be stored once, as the message the brain receives. The same platform message SHALL NOT get a second id. Messages of other senders, forwarded messages, messages in topics other than the main conversation and slash commands SHALL reach the brain as before without an id. Ids with prefix `H` SHALL be read wherever entity ids are read, and an id of another kind SHALL be refused naming the expected kind. When the message cannot be stored, the brain SHALL still receive it, without an id; the coordinator then cannot hand it over and the owner is asked to say it again. The text a copy carries SHALL be at most 4096 characters: the owner's text, cut and ending in `…` when needed, then one line per attachment, whose names are cut to 100 characters.

#### Scenario: Owner's message gets an id

- **GIVEN** the main conversation is chat `-100` thread `5` and the owner is user `975702961`
- **WHEN** user `975702961` writes `交給整理工作室，把 TODO 依模組分組` there
- **THEN** a record `H-12` holds that text and its sent time

#### Scenario: Forwarded message gets no id

- **WHEN** the owner forwards a message from `小明` into the main conversation
- **THEN** no `H-` record is stored and the brain receives the forwarded message as before

#### Scenario: Message in another group gets no id

- **GIVEN** the main conversation is chat `-100` and chat `-200` is another allowed group
- **WHEN** the owner writes in chat `-200`
- **THEN** no `H-` record is stored and that session is not told of the ids

#### Scenario: Long message with attachments still fits a copy

- **GIVEN** owner message `H-12` has 4096 characters of text and two attachments
- **WHEN** the coordinator hands it to a studio
- **THEN** the copy has at most 4096 characters, the text ending in `…` and both attachment lines whole

#### Scenario: Another allowed user's message gets no id

- **GIVEN** user `111` is allowed in the main conversation but is not `chat.admin_id`
- **WHEN** user `111` writes there
- **THEN** no `H-` record is stored

#### Scenario: Message in a home topic gets an id

- **GIVEN** home topics are on for private chat `1001` and `待辦與提醒` is topic `313`
- **WHEN** the owner writes `交給整理工作室` in topic `313`
- **THEN** a record with an `H-` id holds that text with the thread of the main conversation's key

---
### Requirement: The brain sees the id of an owner message

The origin line before a stored owner message SHALL be `[chat_id=<chat> thread=<thread> msg=H-<n>]`; a message without an id SHALL keep `[chat_id=<chat> thread=<thread>]`. The chat and thread SHALL be those of the conversation's key. A message written in a home topic SHALL have ` topic=<topic name>` before the closing bracket, so the coordinator knows what the owner was looking at. The opening briefing of a main-conversation session SHALL say that `msg=H-<n>` is the id of the owner's own words, to be given as `owner_message_ids` when handing work to a studio.

#### Scenario: Origin line carries the id

- **WHEN** the owner's message `H-12` reaches the main session
- **THEN** the turn starts with `[chat_id=-100 thread=5 msg=H-12]`

#### Scenario: Origin line names the home topic

- **GIVEN** home topics are on for private chat `1001` with no `home_thread_id`
- **WHEN** the owner writes message `H-30` in `工作室回報`
- **THEN** the turn starts with `[chat_id=1001 thread= msg=H-30 topic=工作室回報]`

---
### Requirement: Owner messages are kept for 7 days

The system SHALL delete stored owner messages of the main conversation that were sent more than 7 days ago, one minute after start and every 24 hours after, on their own: whether a studio runs and whether the studio cleanup succeeded SHALL NOT matter. Copies of them in studio conversations SHALL follow the studio data retention.

#### Scenario: Old owner message is removed

- **GIVEN** owner message `H-3` was sent 8 days ago
- **WHEN** the daily cleanup runs
- **THEN** `H-3` no longer exists
