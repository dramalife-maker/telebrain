## MODIFIED Requirements

### Requirement: Inbox settings edit watched chats in place

The inbox section SHALL have tabs `私訊`, `群組`, `摘要與保留` and `帳號連線`; the `私訊` and `群組` tab labels SHALL include the number of watched chats of that kind, such as `私訊 7`. When the user account is connected, `私訊` SHALL list direct chats and `群組` SHALL list groups, each tab with a search field, the number selected, and a refresh control; the search text SHALL be shared by the two tabs and each tab SHALL list only chats of its kind, including those found by the account search. Each change SHALL save immediately through the inbox save API. The proactive advice switch SHALL be at the top of `摘要與保留`, SHALL save immediately when changed and SHALL be marked as taking effect immediately. When it is not connected, `帳號連線` SHALL offer `連接帳號`, opening a centered dialog with the steps `取得 API 金鑰`, `驗證碼`, `選對話`. When API credentials are already stored but the session is no longer valid, the section SHALL state that the account is disconnected and inbox collection is paused and SHALL offer `重新登入`, whose dialog skips the credential step, asks for the phone number, code and two-step password as needed, closes on success, and keeps the watched chats and advice setting; a `更換 API 金鑰` control SHALL reveal the credential fields.

#### Scenario: Add a watched group without a wizard

- **GIVEN** the account is connected
- **WHEN** the operator opens `群組` and ticks the group `週末登山社`
- **THEN** it is saved immediately, the page stays on `群組` and its label count grows by one

#### Scenario: Tabs list one kind each

- **GIVEN** the account has the direct chat `小美` and the group `週末登山社`
- **WHEN** the operator opens `私訊`
- **THEN** `小美` is listed and `週末登山社` is not

#### Scenario: Advice switch on the digest tab

- **WHEN** the operator opens `摘要與保留` and ticks `啟用主動建議`
- **THEN** the setting is saved immediately without `儲存並套用`

#### Scenario: Re-login after the session expired

- **GIVEN** stored API credentials, three watched chats and an expired session
- **WHEN** the operator chooses `重新登入`, enters the phone number and code
- **THEN** no credential fields are asked, the dialog closes after login, and the three watched chats are unchanged

### Requirement: Settings page manages inbox whitelist, digest times, and retention

The settings page SHALL let the operator view and edit the watched direct chats and groups through the inbox requirement, the digest clock times, and the retention day settings. The digest times and retention days SHALL be edited in the tab `摘要與保留` and saved with `儲存並套用`. The watched chats SHALL be picked in the tabs `私訊` and `群組` from the chats of the connected account and saved immediately through the inbox save API into SQLite-backed storage, prefilling the display label from the dialog title when available.

#### Scenario: Digest times editable in UI

- **WHEN** the operator changes digest times on the settings page and saves and applies
- **THEN** a subsequent settings load shows the new times

#### Scenario: Chat picker requires a connected account

- **WHEN** the user client is not connected
- **THEN** `私訊` and `群組` offer `前往帳號連線` instead of the chat list
- **WHEN** the user client is connected
- **THEN** the operator can tick chats in the list

#### Scenario: Ticked chat keeps its title as label

- **WHEN** the user client is connected
- **AND** the operator ticks a chat that has a title
- **THEN** the saved whitelist entry includes that title as the display label
