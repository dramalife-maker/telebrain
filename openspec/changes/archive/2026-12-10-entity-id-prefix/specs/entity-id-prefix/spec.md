## Purpose

對人與 AI 顯示的實體編號帶一個字母前綴，讓不同類型的編號在對話中不會混淆；資料庫 id 維持整數。

## ADDED Requirements

### Requirement: Entity ids are shown with a one-letter prefix

Wherever telebrain shows the id of a todo, schedule, inbox advice, followup, memory or project to the owner or to an AI — MCP tool results, Telegram cards and messages, prompts given to an AI, the control console and the Mini App — it SHALL show the id as an uppercase letter, a hyphen and the integer: `T` for todos, `S` for schedules, `A` for inbox advice, `F` for followups, `M` for memories and `P` for projects. Stored ids and HTTP API id fields SHALL remain integers (or digit-only strings for `todo_ref`). JSON integer fields an AI returns to telebrain, Telegram callback data and heartbeat checklist item numbers SHALL NOT change.

#### Scenario: Todo list line uses the prefix

- **WHEN** an AI calls `mytodo_list` and todo 42 is listed
- **THEN** its line starts with `T-42`

#### Scenario: Several todos for one advice

- **WHEN** an inbox advice is linked to todos 12 and 15
- **THEN** its todo label reads `T-15 等 2 筆` or lists `T-12`, `T-15`, never `#12`

#### Scenario: Console and Mini App show the same id as the AI

- **WHEN** the owner opens advice 17 in the console or the Mini App
- **THEN** the advice is labelled `A-17`

### Requirement: Id inputs accept prefixed and bare forms

Every MCP tool argument that takes one of these ids, and `/remember update|remove`, SHALL accept the prefixed form in either letter case, `#N`, a digit string and a JSON integer. When the input carries a different type's letter or is not a positive integer, the tool SHALL reply with an `錯誤：` message naming the expected type and SHALL NOT act.

#### Scenario: Prefixed todo id

- **WHEN** an AI calls `mytodo_complete` with `todo_id` `"T-42"`
- **THEN** todo 42 is completed

#### Scenario: Legacy forms still work

- **WHEN** an AI calls `mytodo_complete` with `todo_id` `42`, `"42"` or `"#42"`
- **THEN** todo 42 is completed

#### Scenario: Wrong prefix is rejected

- **WHEN** an AI calls `mytodo_complete` with `todo_id` `"S-3"`
- **THEN** the reply starts with `錯誤：` and says S-3 is a schedule id and a todo id (T-…) is expected
- **AND** no todo changes

#### Scenario: Ids given in prompts round-trip

- **WHEN** a followup prompt tells the agent to call `followup_complete` with `followup_id=F-4` and the agent does so
- **THEN** followup 4 is completed

### Requirement: Prefixed ids supersede bare #N in other specs

Where another capability's scenario shows one of these ids as `#N`, the displayed form SHALL be the prefixed form defined here.

#### Scenario: Reply card heading

- **WHEN** `mytodo_add` returns the confirmation card for todo 7
- **THEN** the card's first line names `T-7` instead of `#7`