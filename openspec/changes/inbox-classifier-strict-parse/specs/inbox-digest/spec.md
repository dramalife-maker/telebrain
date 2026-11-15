## ADDED Requirements

### Requirement: Classifier answers are parsed strictly

The inbox request classifier SHALL accept an answer only when, after trimming whitespace, surrounding quotes, backticks, asterisks and trailing punctuation and lowercasing, it is exactly `yes` or `no`, or `是` or `否`. Any other answer SHALL be unreadable. For an unreadable answer the classifier SHALL ask again once in a new session; when the second answer is also unreadable it SHALL fail with an error that includes the answer truncated to 200 characters, so that the digest follows the analysis failure path.

#### Scenario: Refusal is not a no

- **WHEN** the model answers `I cannot access that`
- **THEN** the answer is unreadable and the classifier asks again

#### Scenario: Retry succeeds

- **GIVEN** the first answer is unreadable and the second is `yes`
- **WHEN** a message is classified
- **THEN** it is classified as a request after two sessions

#### Scenario: Retry fails

- **GIVEN** both answers are unreadable
- **WHEN** a message is classified
- **THEN** classification fails with an error containing the second answer

##### Example: answers

| Answer | Result |
| ------ | ------ |
| `yes` | request |
| `Yes.` | request |
| `**no**` | not a request |
| `"no"` | not a request |
| `是` | request |
| `否` | not a request |
| `I cannot access that` | unreadable |
| `no idea, maybe yes` | unreadable |
| empty | unreadable |

