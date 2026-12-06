## ADDED Requirements

### Requirement: Informational Advice label

The inbox list row and the Advice detail heading SHALL show a `知會` label for an Advice of kind `fyi`. In the detail heading of an open Advice the kind label (`知會` or `待辦`) SHALL be a button that switches the kind through `POST /api/inbox/advice/{id}/kind`, after which the label and the action row follow the new kind. The toast after saving a memo for a `fyi` Advice SHALL read `已記下 #<id> · 卡片已收進已處理` with undo.

#### Scenario: Informational Advice shows its label

- **WHEN** the inbox lists an Advice of kind `fyi`
- **THEN** its list row and its detail heading show `知會`

#### Scenario: Owner turns an informational Advice into an action

- **GIVEN** the detail of an open `fyi` Advice
- **WHEN** the owner clicks the `知會` label
- **THEN** the kind API is called with `action`
- **AND** the label reads `待辦` and `加入待辦` becomes the primary button

#### Scenario: Adding to todos switches the action row

- **GIVEN** the detail of an open `fyi` Advice
- **WHEN** the owner presses `加入待辦` and it succeeds
- **THEN** the label reads `待辦` and pressing `記下來` later keeps the Advice in the list

### Requirement: Advice memo draft and save

The Advice detail SHALL show a memo draft card below the reply draft and above the action row when the Advice has a memo: its title, content, tag, expiry (`永久` or the date), a note that the content comes from the inbox and must be checked, and, when related memories exist, a choice between `新增一筆` (default) and `取代 #id <title>` for each related memory (expired ones marked). A pencil button SHALL turn the card into an in-place form for title, tag (suggestions from used tags), content, and expiry (+1 week, +1 month, permanent shortcuts); finishing the edit SHALL change only the draft on screen. For kind `fyi` the action row SHALL be `記下來` (primary), `加入待辦`, and dismiss; for kind `action` it SHALL be `加入待辦` (primary), `記下來`, and dismiss. Pressing `記下來` without a memo SHALL open the same form prefilled with the summary (first 60 characters) as title, the summary and facts as content, and the filled tag. Pressing `記下來` SHALL send the draft (and the chosen `replace_id`) to `POST /api/inbox/advice/{id}/memo`. After saving, a `fyi` Advice SHALL leave the pending list with a toast `已記下 #<id>` whose undo restores the Advice and keeps the memory; an `action` Advice SHALL show `已記下 #<id>` linking to that memory in the memory section. An error SHALL be shown in the card without losing the draft.

#### Scenario: Informational memo is saved in one press

- **GIVEN** the detail of a `fyi` Advice with a memo
- **WHEN** the owner presses `記下來`
- **THEN** the memo is posted with `新增一筆`
- **AND** the Advice leaves the pending list and a toast shows `已記下 #<id>` with undo

#### Scenario: Owner edits the draft and replaces an old memory

- **GIVEN** the memo card lists related memory 17 as expired
- **WHEN** the owner edits the title, chooses `取代 #17`, and presses `記下來`
- **THEN** the request carries the edited title and `replace_id = 17`

#### Scenario: Action Advice without memo opens a prefilled form

- **GIVEN** an `action` Advice without memo
- **WHEN** the owner presses `記下來`
- **THEN** a form opens with the summary as title and the summary and facts as content

#### Scenario: Saved action Advice shows the memory

- **WHEN** a memo is saved for an `action` Advice
- **THEN** the Advice stays in the list and its detail shows `已記下 #<id>`

### Requirement: Related section in Advice detail

The Advice detail SHALL end with a `相關 · n` section from `GET /api/inbox/advice/{id}/related` listing related memories and Advice, each marked `記憶` or `卡片` with its reason, expired or handled items dimmed. Clicking a memory SHALL expand its full content in place; clicking an Advice that is in the inbox list SHALL select that Advice, and clicking a handled Advice (not in the list) SHALL expand its full summary in place, dimmed and marked `已處理`. The section SHALL be absent when nothing is related.

#### Scenario: Related section expands a memory

- **GIVEN** the related API returns memory 198 and Advice 209
- **WHEN** the owner opens the Advice detail and clicks memory 198
- **THEN** the section shows `相關 · 2` and memory 198's content expands below it

#### Scenario: No related items hides the section

- **WHEN** the related API returns no memory and no Advice
- **THEN** the Advice detail has no related section
