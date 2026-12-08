## ADDED Requirements

### Requirement: Memory editing uses a side drawer

On the console memory page, the edit button of a memory (pencil icon, accessible name and tooltip `編輯記憶`) and the add-memory button SHALL open a drawer from the right instead of expanding the memory list. The drawer SHALL hold the title, tag, content with a counter `N / 1200`, expiry with the `+1 週`, `+1 月` and `永久` shortcuts, the habit scope for habit memories, and the new-memory scope on the overview; its close button SHALL be the x icon, save SHALL show the save icon with `儲存`, and, when editing, delete SHALL show the trash icon with `刪除` and ask for confirmation. Saving and deleting SHALL use the existing memory APIs and field rules; content over 1200 characters SHALL disable saving. Closing with unsaved changes (close button, backdrop or Esc) SHALL first ask to discard them. Focus SHALL move into the drawer on open and back to the button that opened it on close.

#### Scenario: Edit a memory in the drawer

- **GIVEN** memory 40 titled `部署時間`
- **WHEN** the owner presses its edit button, changes the title to `v2.3 部署時間` and saves
- **THEN** the drawer closes, the list shows `v2.3 部署時間`, and focus returns to memory 40's edit button

#### Scenario: Add a memory with the same drawer

- **WHEN** the owner presses `新增記憶`, fills the content and saves
- **THEN** the memory is added and the list did not expand an inline editor

#### Scenario: Unsaved changes ask before closing

- **WHEN** the owner edits the content and presses Esc
- **THEN** a confirmation to discard appears, and cancelling keeps the drawer open with the edits