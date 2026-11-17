## ADDED Requirements

### Requirement: Todo type group in settings

The Settings tool SHALL list a `待辦類型` group under the System heading. Its summary SHALL read `<n> 個類型` or `尚未建立類型`. Its detail SHALL list the types in order, each with its name, its todo count, rename, move up, move down and delete controls, followed by an add field with `新增`. Adding, renaming, moving and deleting SHALL call the todo type API immediately, SHALL NOT count as unsaved edits and SHALL NOT mark settings pending application; the detail column SHALL state that changes take effect immediately. A rejected name SHALL show the API `error` next to the field and keep the typed text. Deleting SHALL open the shared confirmation dialog naming the type and stating that `<n> 筆待辦會變成無類型` when its todo count is above zero. Move up SHALL be disabled on the first type and move down on the last. The group SHALL be included in the settings search by its name and type names.

#### Scenario: Add a type

- **WHEN** the operator types `工作` and selects `新增`
- **THEN** `工作` is listed and the save bar does not appear

#### Scenario: Delete warns about todos

- **GIVEN** type `工作` is used by 3 todos
- **WHEN** the operator deletes `工作`
- **THEN** the confirmation dialog names `工作` and states `3 筆待辦會變成無類型`

#### Scenario: Duplicate name stays editable

- **GIVEN** a type `工作`
- **WHEN** the operator adds `工作`
- **THEN** the error is shown next to the field and the field still contains `工作`

#### Scenario: Reorder

- **GIVEN** types `生活` then `工作`
- **WHEN** the operator moves `工作` up
- **THEN** the list shows `工作` then `生活` after reload