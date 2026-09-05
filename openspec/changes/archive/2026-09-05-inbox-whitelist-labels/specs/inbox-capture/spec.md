## MODIFIED Requirements

### Requirement: Inbox listen lists are separate DM and group whitelists

The system SHALL persist separate whitelist collections for direct-message chats and group chats. Each entry SHALL identify a chat id and MAY include an optional display label that does not participate in listen matching. An empty whitelist for a collection SHALL mean that collection listens to no chats. The system SHALL NOT provide a blacklist-default mode in which empty means listen-all.

#### Scenario: Empty DM whitelist listens to nothing

- **WHEN** the DM whitelist is empty
- **AND** a private message arrives on the user client
- **THEN** the message is not appended to any inbox JSONL

#### Scenario: Whitelisted DM is captured

- **WHEN** chat id `111` is on the DM whitelist
- **AND** a private message arrives in chat `111`
- **THEN** the message is appended to that chat's inbox JSONL

#### Scenario: Group whitelist is independent of DM whitelist

- **WHEN** group `222` is whitelisted but DM whitelist is empty
- **AND** a private message arrives in chat `111`
- **THEN** the private message is not captured
- **AND** eligible messages in group `222` remain capturable

### Requirement: Settings can edit whitelists manually and from recent chats

The settings UI SHALL allow the operator to add and remove DM and group whitelist entries by chat id and optional display label. When the user client is connected, the settings UI SHALL also offer picking chats from a recent-dialogs list returned by the user client. Picking a dialog SHALL add its chat id to the appropriate whitelist and SHALL prefill the display label from the dialog title when a title is available.

#### Scenario: Manual whitelist edit persists

- **WHEN** the operator adds group id `-100123` via the settings UI and saves
- **THEN** subsequent loads show `-100123` on the group whitelist

#### Scenario: Manual label edit persists

- **WHEN** the operator sets label `客戶群` on group id `-100123` and saves
- **THEN** subsequent loads show label `客戶群` for that entry

#### Scenario: Pick from recent dialogs

- **WHEN** the user client is connected
- **AND** the operator selects a recent dialog titled `小美` with chat id `42` in the settings UI to whitelist
- **THEN** that dialog's chat id is added to the appropriate DM or group whitelist
- **AND** the entry's display label is prefilled as `小美` when the title is present
