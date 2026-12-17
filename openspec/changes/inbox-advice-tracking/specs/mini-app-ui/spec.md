## MODIFIED Requirements

### Requirement: Mini App inbox tab

The inbox tab SHALL list pending, tracked and added-to-todo Advice with their `知會`/`待辦`/`追蹤` label, the tracked ones in a `追蹤中` group between the pending and added-to-todo groups showing whom they wait on and the due date or days waited, not counted as pending and never expired. The Advice detail SHALL show the card content (summary, facts, next step, questions, copyable reply draft, photos), the memo draft card with edit sheet (title, tag with suggestions, content, expiry shortcuts) and new/replace choice (excluding memories saved from this Advice), the related section, a tappable kind label that offers the other two kinds, for a tracked Advice the tracking (等誰, 等什麼, 期限) with an edit sheet, a pending proposal box with adopt and keep, and a fixed bottom bar with discussion, the kind-dependent primary and secondary actions (`記下來` or `加入待辦`, or `催` and `結案` for a tracked Advice), and dismiss. Saving a memo for an informational Advice SHALL remove it from the list with an undo toast that restores it. When the Advice has saved memories, the detail SHALL instead show one green `已記下 #<id>` card per memory in id order with the stored title, content, tag, and expiry from `/mini/api/memories` (or `這筆記憶已刪除` when it no longer exists) and no link to the context page, SHALL hide the draft card, SHALL omit `記下來` from the bottom bar (`加入待辦` is the primary action), and the last card SHALL offer `再記一筆`, which opens the memo sheet prefilled from the draft (or the summary) with `記下來` that sends it and adds another card.

#### Scenario: Informational memo saved from the phone

- **GIVEN** the detail of a `fyi` Advice with a memo
- **WHEN** the owner taps `記下來`
- **THEN** `POST /mini/api/inbox/advice/:id/memo` is sent and the Advice leaves the list with an undo toast

#### Scenario: Saved memory replaces the draft on the phone

- **GIVEN** an `action` Advice whose memo was saved as memory 233
- **WHEN** the owner opens its detail
- **THEN** a green `已記下 #233` card shows the stored title, content, and tag, and the draft card and `記下來` are gone
- **WHEN** the owner taps `再記一筆`, edits the title, and taps `記下來` in the sheet
- **THEN** a second `已記下` card appears after #233

#### Scenario: Kind label switches the bottom bar

- **WHEN** the owner taps the `知會` label of an open Advice and chooses `待辦`
- **THEN** the kind API is called with `action` and `加入待辦` becomes the primary action

#### Scenario: Tracked Advice on the phone

- **GIVEN** open Advice 301 of kind `track` waiting on `王小明`
- **WHEN** the owner opens the inbox tab
- **THEN** Advice 301 is in the `追蹤中` group and its detail bottom bar offers `催` and `結案`
