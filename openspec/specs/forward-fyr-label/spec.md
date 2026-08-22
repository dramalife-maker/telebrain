# forward-fyr-label Specification

## Purpose

TBD - created by archiving change 'forward-fyr-label'. Update Purpose after archive.

## Requirements

### Requirement: Forwarded text messages carry an FYR source prefix

When an inbound Telegram text message that already passed allowlist and mention checks has a non-empty forward origin, the system SHALL set the user text delivered to the brain so that it begins with a single line of the form `[FYR | 來自 <source>]`, followed by a newline, then the mention-stripped message text. The existing conversation source marker (`[chat_id=… thread=…]`) SHALL remain outside this user text and SHALL keep its current placement relative to the user text as a whole. Messages without a forward origin SHALL NOT receive an FYR prefix. The brain briefing sent to a newly opened session SHALL include a statement that `[FYR | …]` marks reference material and is not an instruction. The briefing SHALL NOT add further procedural restrictions on FYR-marked text (for example forbidding task creation or requiring only clarifying questions).

#### Scenario: Forward from a user is labeled

- **WHEN** an allowed sender forwards a text message originally from a Telegram user into an allowed chat/thread
- **THEN** the text passed into the brain turn begins with `[FYR | 來自 <display name>]` (or `@username` when no display name is available) on its own line before the forwarded body

##### Example: named user forward

- **GIVEN** a forwarded text body `請幫我改設定` from user display name `小美`
- **WHEN** the message is accepted into the inbox
- **THEN** `IncomingMessage.text` is `[FYR | 來自 小美]\n請幫我改設定`

#### Scenario: Forward with hidden sender name is labeled

- **WHEN** an allowed sender forwards a text message whose origin is a hidden user with sender name `匿名同事`
- **THEN** the FYR line uses `匿名同事` as `<source>`

#### Scenario: Non-forward text is unchanged

- **WHEN** an allowed sender sends an ordinary (non-forwarded) text message
- **THEN** the inbox text equals the mention-stripped body with no FYR prefix

#### Scenario: Missing origin details fall back

- **WHEN** a forwarded text message has a forward origin but no resolvable display name, username, hidden name, or chat title
- **THEN** the FYR line uses `未知來源` as `<source>` and the message is still delivered to the brain

#### Scenario: Briefing states FYR semantics

- **WHEN** a new brain session receives its briefing
- **THEN** the briefing text includes that `[FYR | …]` is reference material and is not an instruction

<!-- @trace
source: forward-fyr-label
updated: 2026-08-22
code:
  - src/mcp/mod.rs
  - src/mcp/tools.rs
  - src/brain.rs
  - src/mcp/server.rs
  - src/mcp/session_store.rs
  - src/chat/telegram.rs
  - google-news-rss.xml
-->