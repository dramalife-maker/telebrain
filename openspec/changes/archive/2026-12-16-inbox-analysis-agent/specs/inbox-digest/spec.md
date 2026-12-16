## MODIFIED Requirements

### Requirement: Classifier answers are parsed strictly

The inbox request classifier SHALL read the JSON array between the first `[` and the last `]` of the answer, and SHALL keep only objects whose `id` is the number of a message asked and whose `task` is a boolean; an `id` that appears twice SHALL be dropped. A message whose answer is missing SHALL be asked alone. A message asked alone SHALL also accept an answer that, after trimming whitespace, surrounding quotes, backticks, asterisks and trailing punctuation and lowercasing, is exactly `yes` or `no`, or `是` or `否`. Any other answer to a message asked alone SHALL be unreadable: the classifier SHALL ask again once in a new session, and when the second answer is also unreadable it SHALL fail with an error that includes the answer truncated to 200 characters, so that the digest follows the analysis failure path.

#### Scenario: Refusal is not a no

- **WHEN** the model answers `I cannot access that` to a message asked alone
- **THEN** the answer is unreadable and the classifier asks again

#### Scenario: Retry succeeds

- **GIVEN** the first answer is unreadable and the second is `yes`
- **WHEN** a message is classified alone
- **THEN** it is classified as a request after two sessions

#### Scenario: Retry fails

- **GIVEN** both answers are unreadable
- **WHEN** a message is classified alone
- **THEN** classification fails with an error containing the second answer

#### Scenario: Message left out is asked alone

- **GIVEN** three messages and an answer array that leaves out the second and answers the third twice
- **WHEN** they are classified
- **THEN** the second and the third are each asked in a session of their own and get those answers

## ADDED Requirements

### Requirement: Digest classifies messages in batches

The digest SHALL classify the eligible messages it has not classified yet in batches of at most 20 messages, and a batch SHALL also stay within 12000 characters of message text unless one message alone is longer.

#### Scenario: Messages are asked twenty at a time

- **GIVEN** 25 eligible messages
- **WHEN** the digest runs
- **THEN** the classifier is asked twice, with 20 and then 5 messages

### Requirement: Classified messages are not asked again after a failed run

The digest SHALL keep, in memory, the classification of each message of every batch that succeeded, and a later run SHALL ask only the messages without one. The kept classifications SHALL be dropped once the digest is saved, and are lost when the process restarts.

#### Scenario: A failed run asks only the rest next time

- **GIVEN** 25 eligible messages and a classifier whose second batch fails
- **WHEN** the digest runs twice
- **THEN** the second run asks only the last five messages
