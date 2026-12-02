## MODIFIED Requirements

### Requirement: Settings can edit whitelists manually and from recent chats

When the user client is connected, the settings inbox section's `監聽的對話` tab SHALL list the watched chats first, followed by the recent dialogs returned by the user client, each with a checkbox; ticking or unticking a chat SHALL save the whitelists immediately, and a newly ticked dialog SHALL take its title as the display label when a title is available. The search field SHALL first filter the listed chats by name or chat id; when nothing listed matches, the tab SHALL search the account's dialogs through `GET /settings/api/inbox/search-dialogs` and list the results the same way. When that search also finds nothing, the tab SHALL offer `用 Chat ID 加入`, taking a chat id, a choice of `私訊` or `群組` and an optional display label, and adding the chat to that whitelist with an immediate save. A chat id that is not an integer SHALL be refused in the form without saving. A chat id already on a whitelist SHALL not be added twice.

#### Scenario: Watched chat outside the recent dialogs stays listed first

- **GIVEN** group `-100123` labelled `客戶群` is watched and is not among the recent dialogs
- **WHEN** the operator opens `監聽的對話`
- **THEN** `客戶群` is listed first and ticked

#### Scenario: Pick from recent dialogs

- **WHEN** the user client is connected
- **AND** the operator ticks the recent dialog titled `小美` with chat id `42`
- **THEN** chat id `42` is saved on the DM whitelist with label `小美`

#### Scenario: Search reaches beyond the recent dialogs

- **GIVEN** the account has a group `舊同事群` that is not among the recent dialogs
- **WHEN** the operator types `舊同事` in the search field
- **THEN** `舊同事群` is listed and can be ticked

#### Scenario: Manual chat id when search finds nothing

- **GIVEN** a search for `-100999` finds no dialog
- **WHEN** the operator chooses `用 Chat ID 加入`, enters `-100999`, picks `群組` and confirms
- **THEN** `-100999` is saved on the group whitelist and listed ticked

#### Scenario: Invalid chat id

- **WHEN** the operator enters `abc` in `用 Chat ID 加入`
- **THEN** the form shows an error and nothing is saved

## ADDED Requirements

### Requirement: Dialog search over the whole account

The system SHALL expose `GET /settings/api/inbox/search-dialogs` under the same same-origin check as the other settings APIs, taking a query `q` of 1 to 100 characters after trimming. It SHALL read the account's dialogs page by page, at most 1000 dialogs, and SHALL return `{ "ok": true, "connected": true, "dialogs": [...] }` with at most 50 dialogs whose title contains `q` ignoring case or whose chat id equals `q`, each with `chat_id`, `title` and `is_group` as in `recent-dialogs`. The read dialog list MAY be kept in memory for up to 5 minutes per connection and SHALL be dropped when the account disconnects. A blank or longer `q` SHALL return HTTP 400 with `error`. When the user client is not connected the response SHALL be `{ "ok": true, "connected": false, "dialogs": [] }`. A Telegram error SHALL return HTTP 502 with `error`; a flood wait SHALL state how many seconds to wait.

#### Scenario: Search finds an older group

- **GIVEN** a fake user client whose dialogs, read 100 per page, include `舊同事群` as the 180th dialog
- **WHEN** the panel requests `search-dialogs?q=舊同事`
- **THEN** the response lists `舊同事群`

#### Scenario: Not connected

- **WHEN** the panel requests `search-dialogs?q=x` while the user client is not connected
- **THEN** the response is `connected` false with no dialogs

#### Scenario: Repeated searches reuse the list

- **GIVEN** a search was answered less than 5 minutes ago on the same connection
- **WHEN** the panel searches again with another query
- **THEN** no dialog page is requested from Telegram
