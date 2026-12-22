## ADDED Requirements

### Requirement: Automatic asking needs a message addressed to the owner

An Advice from a group SHALL be asked about automatically only when at least one captured inbound message it owns is addressed to the owner, that is, not an unaddressed group message. When none is, or none of its messages can be found in the chat log, nothing SHALL be sent from the owner account, no attempt SHALL be marked, and the owner SHALL still be able to send the draft themselves. The rule SHALL be checked again for the content of every re-evaluation. Advice from direct chats SHALL NOT be affected.

#### Scenario: Talk between others is never answered automatically

- **GIVEN** group -100 allows automatic asking and Advice 30 owns only unaddressed message 800 (an Advice made while unaddressed messages were screened), with a reply draft that holds a question
- **WHEN** the time to ask has passed
- **THEN** nothing is sent to group -100 and no attempt is marked

#### Scenario: Naming the owner later allows it

- **GIVEN** Advice 30 owned only unaddressed message 800
- **WHEN** message 805 that mentions the owner joins Advice 30 and every other condition holds
- **THEN** the draft may be asked automatically
