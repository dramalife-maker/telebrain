## ADDED Requirements

### Requirement: Fallback only fetches a document proven to be the same message

The oversized document fallback SHALL fetch by message id only in channels and supergroups, where message ids are shared across accounts. In private chats and basic groups the fallback SHALL NOT fetch by the Bot API message id; an implementation SHALL either locate the message in the expected conversation by matching sender, time, file name and size, or decline and keep the failure notice. Before downloading, the implementation SHALL verify that the fetched message belongs to the expected conversation and SHALL decline otherwise.

#### Scenario: Private chat with a colliding message id

- **GIVEN** an oversized document sent to the bot in a private chat, and a user-client message in another conversation with the same numeric id
- **WHEN** the fallback runs
- **THEN** the unrelated message is not downloaded, and the agent prompt carries either the correctly matched document or the failure notice

#### Scenario: Supergroup fetch by id

- **GIVEN** an oversized document in a supergroup
- **WHEN** the fallback runs
- **THEN** it fetches that message by id through the channel API and downloads it after confirming the peer matches
