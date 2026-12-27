# configurable-home-thread Specification

## Purpose

TBD - created by archiving change 'configurable-home-thread'. Update Purpose after archive.

## Requirements

### Requirement: Optional home_thread_id selects the operator home thread

`ChatConfig` SHALL expose an optional `home_thread_id` field. When the field is omitted or YAML/JSON null, the operator home internal thread id for `chat.group_id` SHALL be `None` (today's behavior). When set to an integer topic id other than `1`, the operator home internal thread id SHALL be that integer rendered as a decimal string. Config load MUST fail fast if `home_thread_id` is the integer `1`.

#### Scenario: Omitted home_thread_id keeps None home

- **WHEN** config omits `chat.home_thread_id` or sets it to null
- **THEN** the operator home key is `(group_id, None)`

#### Scenario: Non-1 home_thread_id becomes the home string

- **WHEN** config sets `chat.home_thread_id: 42` and `chat.group_id: -100`
- **THEN** the operator home key is `("-100", "42")`

#### Scenario: Reject literal 1 as home_thread_id

- **WHEN** config sets `chat.home_thread_id: 1`
- **THEN** config load fails with a validation error naming `home_thread_id`

##### Example: home_thread_id values

| config value | home internal thread |
| --- | --- |
| omitted / null | `None` |
| `42` | `"42"` |
| `1` | load fails |


<!-- @trace
source: configurable-home-thread
updated: 2026-08-09
code:
  - src/brain.rs
  - src/main.rs
  - README.md
  - config.example.yaml
  - src/config.rs
-->

---
### Requirement: Startup hello is delivered to the operator home key

After the brain becomes ready, the system SHALL send the startup hello message to `chat.group_id` using the operator home internal thread id (omitting the API thread field when home is `None`, otherwise targeting that topic). While home topics are on (see `telegram-home-topics`), it SHALL be sent to the home topic `跟協調者聊天` instead, with the fallback of that capability. The hello body content rules (current brain agent name, optional model, and optional operator salutation when configured) SHALL remain unchanged by this home-thread capability.

#### Scenario: Hello uses configured home thread

- **WHEN** telebrain finishes brain startup and `home_thread_id` is `42`
- **THEN** the hello message is sent to `group_id` with internal thread `"42"`

#### Scenario: Hello without home_thread_id targets General

- **GIVEN** home topics are off
- **WHEN** telebrain finishes brain startup and `home_thread_id` is omitted
- **THEN** the hello message is sent to `group_id` with internal thread `None`

#### Scenario: Hello goes to the coordinator topic

- **GIVEN** home topics are on and `跟協調者聊天` is topic `310`
- **WHEN** telebrain finishes brain startup and `home_thread_id` is omitted
- **THEN** the hello message is sent to `group_id` topic `310`

---
### Requirement: Main-chat classification follows operator home for group_id

While home topics are on, the chat `group_id` without a topic, its home topics and its retired home topics SHALL be classified as the operator home, and their messages SHALL use the operator home key (see `telegram-home-topics`). For every other key the system SHALL classify a `(chat_id, thread_id)` as main-chat as follows: if `home_thread_id` is set (non-null) and `chat_id` equals `group_id`, the key is main-chat if and only if `thread_id` equals the operator home string; otherwise the key is main-chat if and only if `thread_id` is `None`. All main-only behaviors that previously keyed off `thread_id` absence MUST use this classification, including main-chat briefing, memory injection, live memory notify, and continuation-summary capture/injection on TTL or `/reset`.

#### Scenario: Configured home on group_id is main-chat

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** a new underlying session opens for `(G, "42")`
- **THEN** that session receives main-chat briefing and eligible memory/summary injection

#### Scenario: General on group_id is not main-chat when home is set

- **GIVEN** `group_id = G`, `home_thread_id = 42` and home topics are off
- **WHEN** a session exists for `(G, None)`
- **THEN** that session is not treated as main-chat for memory notify or summary capture/injection

#### Scenario: Other chats still use None as main-chat

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** a new underlying session opens for `(C, None)` where `C != G`
- **THEN** that session is treated as main-chat for that chat

#### Scenario: Unset home preserves None-as-main everywhere

- **GIVEN** `home_thread_id` is omitted
- **WHEN** any chat has `thread_id = None`
- **THEN** that key is main-chat as before this change

#### Scenario: Home topics are main-chat

- **GIVEN** home topics are on for private chat `G`, `home_thread_id` is omitted and `工作室回報` is topic `312`
- **WHEN** a message arrives in topic `312` of `G`
- **THEN** it is handled with the key `(G, None)` and is main-chat

---
### Requirement: Operator home thread cannot be closed via /close

The system SHALL reject `/close` when the command targets the operator home key for `chat.group_id` (the configured `home_thread_id` string, or `thread_id = None` General when home is unset), or a home topic of `telegram-home-topics`. Rejection SHALL leave the Telegram topic (or General) and any `sessions` row unchanged.

#### Scenario: Configured home rejects /close

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** admin sends `/close` in topic `42` of `G`
- **THEN** the system returns an error
- **AND** does not call `close_thread` for that topic

#### Scenario: Unset home General rejects /close

- **GIVEN** `home_thread_id` is omitted
- **WHEN** admin sends `/close` in `group_id` with `thread_id = None`
- **THEN** the system returns an error or usage string
- **AND** does not call `close_thread`

#### Scenario: Home topic rejects /close

- **GIVEN** home topics are on and `收件匣` is topic `314`
- **WHEN** admin sends `/close` in topic `314`
- **THEN** the system returns an error
- **AND** does not call `close_thread` for that topic
