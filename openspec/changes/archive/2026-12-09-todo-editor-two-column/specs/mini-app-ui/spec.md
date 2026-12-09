## ADDED Requirements

### Requirement: Mini App todo sheet shows a parameter table

The Mini App edit-todo sheet SHALL show the note (備註) field directly below the type field with at least 6 visible lines, growing with its content, and below it a collapsible `參數（N）` section (N = number of keys, collapsed by default, expanded automatically when a required connector parameter is empty) holding the same parameter table as the console todo editor (raw keys, connector rows first and fixed, other keys renamable and removable with a trash icon, an `新增參數` button, clearing a value removes the key, kept rows on type change, blank or duplicate keys block saving), laid out for the narrow screen with the key above its value in each row. Saving SHALL send only the changed keys as `params` in the existing `PATCH`. The Mini App gateway SHALL allow reading the connector parameter definitions the table needs, without any connector token or URL.

#### Scenario: Edit a parameter on the phone

- **GIVEN** a todo of type `工作` whose connector defines `assignee`
- **WHEN** the owner opens it in the Mini App, enters `wynne` in `assignee` and saves
- **THEN** the PATCH sends `params` `{"assignee":"wynne"}`

#### Scenario: Remove an extra key on the phone

- **GIVEN** a todo with params `{"ticket_url":"x"}`
- **WHEN** the owner removes the `ticket_url` row in the Mini App and saves
- **THEN** the PATCH sends `params` `{"ticket_url":""}`

#### Scenario: Note comes first and parameters are folded

- **GIVEN** a todo with 3 params and a long note
- **WHEN** the owner opens it in the Mini App
- **THEN** the note field shows below the type with at least 6 lines and the section `參數（3）` is collapsed below it
- **AND** tapping `參數（3）` shows the parameter table