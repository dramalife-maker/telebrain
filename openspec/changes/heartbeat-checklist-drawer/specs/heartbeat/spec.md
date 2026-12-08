## ADDED Requirements

### Requirement: Custom checklist is edited in a side drawer

The heartbeat page SHALL show the custom checklist as a summary row with the number of non-blank lines (`N 條`, or `尚未設定` when empty) and an icon-only edit button (pencil icon, accessible name and tooltip `編輯自訂項目`) instead of an inline text box. The button SHALL open a drawer from the right, styled like the Agent page drawer, with the title `自訂項目`, the note `HEARTBEAT.md`, a monospace text box loaded with the current checklist, an unsaved marker and a save button. Saving SHALL use the existing checklist API, close the drawer and update the summary; a failed save SHALL keep the drawer open with the error. Closing with unsaved changes (close button, backdrop or Esc) SHALL first ask to discard them. Focus SHALL move to the text box on open and back to the edit button on close. The drawer close button SHALL be the x icon and the save button SHALL show the save icon with `儲存`.

#### Scenario: Edit and save in the drawer

- **GIVEN** the checklist has 2 non-blank lines
- **WHEN** the owner opens the drawer, adds a line and saves
- **THEN** the drawer closes and the summary shows `3 條`

#### Scenario: Closing with unsaved changes asks first

- **WHEN** the owner edits the text and presses Esc
- **THEN** a confirmation to discard the changes appears, and cancelling keeps the drawer open with the edits