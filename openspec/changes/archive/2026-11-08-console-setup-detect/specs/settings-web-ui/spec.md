## ADDED Requirements

### Requirement: Setup chat detection endpoint

The system SHALL expose `POST /settings/api/setup/detect` under the same same-origin check as the settings API, accepting a `token`. When the runtime mode is running it SHALL return HTTP 409 without calling Telegram. When `token` is the mask placeholder it SHALL use the stored token. It SHALL validate the token format, call Telegram `getMe`, then call `getUpdates` with `limit` 100, `timeout` 0 and `allowed_updates` `["message"]` and without `offset`. The response SHALL contain the bot username and the chats seen, de-duplicated by chat id keeping the latest message, excluding channels, ordered newest first, each with `chat_id`, `kind`, `title`, `from_id`, `from_name` and `last_at`. The token SHALL NOT appear in the response or in logs. Requests to Telegram SHALL time out after 10 seconds.

#### Scenario: Running runtime refuses detection

- **GIVEN** the full runtime is running
- **WHEN** the panel requests `POST /settings/api/setup/detect`
- **THEN** the status is 409 and no request is sent to Telegram

#### Scenario: Updates are not acknowledged

- **WHEN** detection calls `getUpdates`
- **THEN** the request carries no `offset`

##### Example: error mapping

| Condition | Status | Message |
| --------- | ------ | ------- |
| token format invalid | 400 | `Bot token 格式不正確` |
| `getMe` returns 401 | 400 | `Bot token 無效，請到 @BotFather 確認` |
| `getUpdates` returns 409 | 400 | `這個 bot 設定了 webhook，請先移除 webhook 再偵測` |
| timeout or network error | 502 | `連不到 Telegram，請檢查網路後再試` |
| no messages | 200 | `chats` is empty |

##### Example: de-duplication

- **GIVEN** updates: private chat `10000001` at 05:00, group `-100200300` at 05:01, private chat `10000001` at 05:02, channel `-1009` at 05:03
- **WHEN** detection runs
- **THEN** `chats` is `[10000001 (05:02), -100200300 (05:01)]`

## MODIFIED Requirements

### Requirement: First-run simple setup form

When `GET /settings/api/config` returns `source` `template`, the Settings tool SHALL default to a two-step setup form: step one takes the Telegram bot token and checks its format as it is typed; step two, available once the format is valid, offers chat detection through `POST /settings/api/setup/detect` and a manual entry option for the admin id and home group id. Choosing a detected private chat SHALL fill the admin id from the sender and leave the home group id empty; choosing a detected group SHALL fill the admin id from the sender and the home group id from the chat. The form SHALL offer one primary action, Save and Start, that saves and applies without the apply confirmation dialog and then shows a completion view, plus a control to open advanced settings. The simple form SHALL NOT require the operator to edit the allowlist, brain, agents, or system sections. Saving from the simple form SHALL submit a full configuration that includes the template defaults for unspecified fields and an `allowed` map containing exactly one entry whose key is the home group id and whose `user_ids` contain the admin id with `require_mention` false. When the home group id is empty, the admin id SHALL be used as the home group id.

#### Scenario: Template opens simple form

- **GIVEN** the database has no settings rows
- **WHEN** the Settings tool loads
- **THEN** the simple setup form is shown
- **AND** the four-section advanced navigation is not the default view

#### Scenario: Simple save synthesizes allowlist

- **GIVEN** the simple setup form with bot token `t`, admin id `1`, and group id `-100`
- **WHEN** the operator saves
- **THEN** the written settings have `chat.token` `t`, `chat.admin_id` `1`, `chat.group_id` `-100`
- **AND** `chat.allowed` contains key `-100` with `user_ids` including `1`

##### Example: synthesized allowed

- **GIVEN** admin id `42` and group id `-100123`
- **WHEN** simple save runs
- **THEN** `chat.allowed` is `{ "-100123": { "user_ids": [42], "require_mention": false } }`

#### Scenario: Advanced settings available

- **GIVEN** the simple setup form is visible
- **WHEN** the operator chooses advanced settings
- **THEN** the existing four-section settings form is shown

#### Scenario: Empty home group uses the private chat

- **GIVEN** the setup form with admin id `42` and an empty home group id
- **WHEN** the operator saves
- **THEN** `chat.group_id` is `42`
- **AND** `chat.allowed` is `{ "42": { "user_ids": [42], "require_mention": false } }`

#### Scenario: Pick a detected group

- **GIVEN** detection returned group `家` with chat id `-100200300` sent by user `10000001`
- **WHEN** the operator picks `家`
- **THEN** the admin id is `10000001` and the home group id is `-100200300`

#### Scenario: Detection step locked until the token is valid

- **WHEN** the token field holds `abc`
- **THEN** the detection control is disabled and a format hint is shown
