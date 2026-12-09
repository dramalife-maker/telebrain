## ADDED Requirements

### Requirement: Mini App todo sheet shows a parameter table

The Mini App edit-todo sheet SHALL show, below the type field, the same parameter table as the console todo editor (raw keys, connector rows first and fixed, other keys renamable and removable with a trash icon, an `新增參數` button, clearing a value removes the key, kept rows on type change, blank or duplicate keys block saving), laid out for the narrow screen with the key above its value in each row. Saving SHALL send only the changed keys as `params` in the existing `PATCH`. The Mini App gateway SHALL allow reading the connector parameter definitions the table needs, without any connector token or URL.

#### Scenario: Edit a parameter on the phone

- **GIVEN** a todo of type `工作` whose connector defines `assignee`
- **WHEN** the owner opens it in the Mini App, enters `wynne` in `assignee` and saves
- **THEN** the PATCH sends `params` `{"assignee":"wynne"}`

#### Scenario: Remove an extra key on the phone

- **GIVEN** a todo with params `{"ticket_url":"x"}`
- **WHEN** the owner removes the `ticket_url` row in the Mini App and saves
- **THEN** the PATCH sends `params` `{"ticket_url":""}`