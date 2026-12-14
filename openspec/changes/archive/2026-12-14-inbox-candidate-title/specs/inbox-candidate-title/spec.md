## Purpose

Inbox candidates carry a short AI title so the digest confirm list and todos added from candidates say what is to be done, with a clean fallback instead of the `[inbox]` header line.

## ADDED Requirements

### Requirement: Classifier gives a title for tasks

When the digest classifier judges a message to be a task it SHALL also return a short title, which the system SHALL normalize (control characters and newlines to spaces, trimmed, at most 40 characters, blank as none) and store with the candidate in the same transaction. A missing or unreadable title SHALL leave the candidate without a title and SHALL NOT fail the digest.

#### Scenario: Task gets a title

- **WHEN** the classifier answers `yes` with title `確認明天會議改 3 點`
- **THEN** the stored candidate has that title

#### Scenario: Bad title does not fail the digest

- **WHEN** the classifier answers `yes` with a 100-character, multi-line title
- **THEN** the digest succeeds and the candidate title is the first 40 characters with newlines replaced by spaces

#### Scenario: Missing title is tolerated

- **WHEN** the classifier answers `yes` without a title
- **THEN** the candidate is stored without a title and the digest succeeds

### Requirement: Confirm list shows the title

The Telegram confirm list entry SHALL be `[chat] sender: title` when the candidate has a title, the title taking the place of the message snippet, and its existing label otherwise.

#### Scenario: Entry shows title

- **WHEN** a candidate with title `確認明天會議改 3 點` from sender `小美` in chat `設計群` is listed
- **THEN** its entry shows `[設計群] 小美: 確認明天會議改 3 點`, without the message snippet

### Requirement: Todos from candidates use the title or a clean fallback

Adding a candidate to the todos from Telegram or the console SHALL title the todo with the candidate title; without one it SHALL use `<chat title> 的訊息`, or `收件匣訊息` when the chat title is missing. An advice added to the todos without an AI title SHALL use the same fallback. No todo title SHALL start with `[inbox]`. The todo content SHALL keep its existing format.

#### Scenario: Candidate with title

- **WHEN** the owner adds a candidate titled `確認明天會議改 3 點` from chat `設計群`
- **THEN** the todo title is `確認明天會議改 3 點`

#### Scenario: Candidate without title

- **WHEN** the owner adds a candidate without a title from chat `設計群`
- **THEN** the todo title is `設計群 的訊息`

#### Scenario: No chat title either

- **WHEN** the candidate has neither a title nor a chat title
- **THEN** the todo title is `收件匣訊息`
