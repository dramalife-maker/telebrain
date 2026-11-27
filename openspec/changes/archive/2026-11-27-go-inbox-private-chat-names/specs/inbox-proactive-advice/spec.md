## ADDED Requirements

### Requirement: Missing chat title is resolved before Advice delivery

Before an Advice notification is sent, a batch without a usable chat title SHALL be given the chat title the user client reports for its source chat, and that title SHALL be stored on the batch. Only when no title is found SHALL the notification use the chat id with the temporary-unavailability label. A failed lookup SHALL NOT fail delivery. Batches already sent SHALL NOT be changed.

#### Scenario: Private chat named at delivery

- **GIVEN** an Advice batch from private chat `998298415` without a chat title, and the user client reports the title `小美` for that chat
- **WHEN** the notification is delivered
- **THEN** its source is `小美` and the batch keeps `小美` as its chat title after reload

#### Scenario: Title not found

- **GIVEN** the user client reports no title for the source chat
- **WHEN** the notification is delivered
- **THEN** its source is `Chat 998298415（名稱暫時無法取得）` and delivery succeeds
