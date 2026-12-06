## MODIFIED Requirements

### Requirement: Advice memo draft and save

The Advice detail SHALL show a memo draft card below the reply draft and above the action row when the Advice has a memo and no saved memory: its title, content, tag, expiry (`永久` or the date), a note that the content comes from the inbox and must be checked, and, when related memories exist, a choice between `新增一筆` (default) and `取代 #id <title>` for each related memory (expired ones marked) excluding memories saved from this Advice. A pencil button SHALL turn the card into an in-place form for title, tag (suggestions from used tags), content, and expiry (+1 week, +1 month, permanent shortcuts); finishing the edit SHALL change only the draft on screen. While the Advice has no saved memory, for kind `fyi` the action row SHALL be `記下來` (primary), `加入待辦`, and dismiss; for kind `action` it SHALL be `加入待辦` (primary), `記下來`, and dismiss. Pressing `記下來` without a memo SHALL open the same form prefilled with the summary (first 60 characters) as title, the summary and facts as content, and the filled tag. Pressing `記下來` SHALL send the draft (and the chosen `replace_id`) to `POST /api/inbox/advice/{id}/memo`. After saving, a `fyi` Advice SHALL leave the pending list with a toast `已記下 #<id>` whose undo restores the Advice and keeps the memory. When the Advice has saved memories, the detail SHALL instead show, in id order, one green `已記下 #<id>` card per memory with the stored title, content, tag, and expiry and a `在情境頁查看` link to that memory (or `這筆記憶已刪除` when it no longer exists), SHALL hide the draft card, and SHALL omit `記下來` from the action row; the last saved card SHALL offer `再記一筆`, which opens the memo form prefilled from the draft (or the summary) and adds another saved card after saving. An error SHALL be shown in the card or form without losing the draft.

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

#### Scenario: Saved action Advice shows the stored memory

- **GIVEN** an `action` Advice whose memo was saved as memory 233 with title `ACME 採購窗口改為 Cathy` and tag `ACME`
- **WHEN** the owner opens its detail
- **THEN** a green `已記下 #233` card shows that title, its content, `# ACME`, and its expiry
- **AND** no memo draft card is shown and the action row has no `記下來`

#### Scenario: Saving another memory adds a card

- **GIVEN** the detail shows saved memory 233
- **WHEN** the owner presses `再記一筆`, edits the title, and presses `記下來`
- **THEN** a new memory is posted and a second `已記下` card appears after #233

#### Scenario: Deleted saved memory

- **GIVEN** an Advice whose saved memory 233 has been deleted from the memory section
- **WHEN** the owner opens its detail
- **THEN** the saved card reads `已記下 #233（這筆記憶已刪除）`
