## MODIFIED Requirements

### Requirement: Settings can edit whitelists manually and from recent chats

When the user client is connected, the settings inbox section's `私訊` and `群組` tabs SHALL each list the watched chats of that kind first, followed by the recent dialogs of that kind returned by the user client, each with a checkbox; ticking or unticking a chat SHALL save the whitelists immediately, and a newly ticked dialog SHALL take its title as the display label when a title is available. The search field SHALL first filter the listed chats by name or chat id; when nothing listed in either tab matches, the tabs SHALL search the account's dialogs through `GET /settings/api/inbox/search-dialogs` and list each result in the tab of its kind. When that search also finds nothing, the tab SHALL offer `用 Chat ID 加入`, taking a chat id, a choice of `私訊` or `群組` preset to the kind of the current tab, and an optional display label, and adding the chat to that whitelist with an immediate save. A chat id that is not an integer SHALL be refused in the form without saving. A chat id already on a whitelist SHALL not be added twice.

#### Scenario: Watched chat outside the recent dialogs stays listed first

- **GIVEN** group `-100123` labelled `客戶群` is watched and is not among the recent dialogs
- **WHEN** the operator opens `群組`
- **THEN** `客戶群` is listed first and ticked

#### Scenario: Pick from recent dialogs

- **WHEN** the user client is connected
- **AND** the operator ticks the recent dialog titled `小美` with chat id `42` in `私訊`
- **THEN** chat id `42` is saved on the DM whitelist with label `小美`

#### Scenario: Search reaches beyond the recent dialogs

- **GIVEN** the account has a group `舊同事群` that is not among the recent dialogs
- **WHEN** the operator types `舊同事` in the search field and opens `群組`
- **THEN** `舊同事群` is listed and can be ticked

#### Scenario: Manual chat id when search finds nothing

- **GIVEN** a search for `-100999` finds no dialog and the operator is on `群組`
- **WHEN** the operator chooses `用 Chat ID 加入`, enters `-100999` and confirms with the preset `群組`
- **THEN** `-100999` is saved on the group whitelist and listed ticked

#### Scenario: Invalid chat id

- **WHEN** the operator enters `abc` in `用 Chat ID 加入`
- **THEN** the form shows an error and nothing is saved
