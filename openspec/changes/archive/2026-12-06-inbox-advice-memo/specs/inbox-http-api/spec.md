## ADDED Requirements

### Requirement: Save an Advice memo to long-term memory

`POST /api/inbox/advice/{id}/memo` SHALL accept `title`, `content`, `tag`, `expires_at`, and optional `replace_id`, validated by the long-term memory rules. The Advice SHALL be sent and not dismissed or resolved (an Advice shown as expired in the inbox MAY still be saved); otherwise the API SHALL answer 400 with `這則建議已處理`. Without `replace_id` it SHALL insert a global memory with `source_advice_id` set to the Advice id and answer `{ok: true, memory_id}`; with `replace_id` it SHALL replace that memory's content, title, tag, and expiry and set its `source_advice_id` to the Advice id, answering 404 when the memory does not exist. When the Advice kind is `fyi` the same transaction SHALL dismiss the Advice and the answer SHALL carry `dismissed: true`; an `action` Advice SHALL keep its state. Validation errors and a full global scope SHALL answer 400 without writing anything and without dismissing. `GET /api/inbox` SHALL include for each Advice its `kind`, its `memo` (or null), and `memories`, the memories whose `source_advice_id` is that Advice, each with id and display title.

#### Scenario: Informational memo is saved and the Advice leaves the list

- **GIVEN** a sent open Advice 212 of kind `fyi`
- **WHEN** `POST /api/inbox/advice/212/memo` is sent with title `ProjectX v2.3 部署時間`, content, tag `ProjectX`, and expires_at `2026-12-12`
- **THEN** a global memory is inserted with `source_advice_id = 212`
- **AND** Advice 212 is dismissed and the answer carries `dismissed: true`

#### Scenario: Action memo keeps the Advice open

- **GIVEN** a sent open Advice 215 of kind `action`
- **WHEN** a memo is saved for it
- **THEN** a global memory is inserted with `source_advice_id = 215`
- **AND** Advice 215 stays open and `GET /api/inbox` lists that memory under its `memories`

#### Scenario: Memo replaces an existing memory

- **GIVEN** memory 17 exists
- **WHEN** a memo is saved for Advice 212 with `replace_id = 17`
- **THEN** memory 17 holds the new content, title, tag and expiry and `source_advice_id = 212`
- **AND** no new memory is inserted

#### Scenario: Invalid memo writes nothing

- **WHEN** a memo with a 61-character title is saved for an open `fyi` Advice
- **THEN** the API answers 400 with the title length error
- **AND** no memory is written and the Advice is not dismissed

#### Scenario: Handled Advice rejects a memo

- **WHEN** a memo is saved for a dismissed Advice
- **THEN** the API answers 400 with `這則建議已處理`

### Requirement: Advice kind can be changed

`POST /api/inbox/advice/{id}/kind` with `{kind}` equal to `action` or `fyi` SHALL change only the stored kind of an open Advice; for an Advice that is not open it SHALL answer 400 with `這則建議已處理`, and any other kind value SHALL answer 400. Linking an Advice to a todo (console or Telegram add to todos, or the assistant's `mytodo_add` with `advice_id`) SHALL set its kind to `action` in the same transaction as writing `todo_ref`. Saving a memo for an Advice whose kind is `action` SHALL NOT dismiss it.

#### Scenario: Adding an informational Advice to todos makes it an action

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** it is added to todos
- **THEN** its kind becomes `action` and its `todo_ref` is set
- **AND** a memo saved for it afterwards does not dismiss it

#### Scenario: Owner switches the kind manually

- **GIVEN** an open Advice 212 of kind `fyi`
- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "action"}`
- **THEN** Advice 212 has kind `action` and stays open without a todo

#### Scenario: Unknown kind is rejected

- **WHEN** `POST /api/inbox/advice/212/kind` is sent with `{"kind": "todo"}`
- **THEN** the API answers 400 and the kind is unchanged

### Requirement: Related memories and Advice

`GET /api/inbox/advice/{id}/related` SHALL return up to 3 related memories and up to 3 related Advice. Related memories SHALL be chosen by the long-term memory similarity rule against the Advice memo (or, without a memo, its summary as title and its filled tag), over all memories with expired ones marked, each with id, display title, tag, expired, and reason (`同標籤`, `標題相近`, or both). Related Advice SHALL be other Advice still kept, scored +2 for the same source chat and topic, +1 for the same chat only, and +1 per distinct character bigram shared by the summaries, keeping scores of at least 2 ordered by score then id descending, each with id, summary, status (`待處理`, `已轉待辦`, or `已處理`), and reason (`同話題`, `同群組`, `內容相近`).

#### Scenario: Related lists the same-tag memory and the same-chat Advice

- **GIVEN** Advice 212 from `ProjectX 開發群` with memo tag `ProjectX`, memory 198 tagged `ProjectX`, and resolved Advice 188 from the same chat and topic
- **WHEN** `GET /api/inbox/advice/212/related` is called
- **THEN** memories include 198 with reason `同標籤`
- **AND** advice includes 188 with reason `同話題` and status `已處理`

#### Scenario: Unrelated items are not listed

- **GIVEN** a memory with another tag and no shared title bigram, and an Advice from another chat with no shared summary bigram
- **WHEN** related is requested
- **THEN** neither appears
