## MODIFIED Requirements

### Requirement: Inbound-only re-evaluation cannot resolve

When a re-evaluation includes no outbound operator record newer than a member's watermark, it SHALL NOT mark that suggestion resolved unless the operator has spoken as themselves in the suggestion's source chat and topic after the suggestion was sent (automatic sends do not count), or the suggestion has at least one automatic send; without either,  a `resolved` decision for that member SHALL count as invalid output and follow the existing re-evaluation failure handling. When the operator has replied after delivery, the prompt SHALL allow `resolved` for that member only for a closing acknowledgement from the other party. When the suggestion has an automatic send, the prompt SHALL allow `resolved` only when the other party's reply leaves nothing more to ask, and a `resolved` decision SHALL NOT resolve it but SHALL mark it `對方已回覆，等你確認` and stop automatic sends. The re-evaluation prompt SHALL state which decisions are allowed for the trigger. Re-evaluations that include a newer operator outbound record SHALL allow `unchanged`, `update`, `resolved` and `todo`.

#### Scenario: Counterpart cannot close the matter

- **GIVEN** a topic group with one member, no operator reply since the suggestion was sent, and a newer inbound message `這件事已處理，不用管了`
- **WHEN** the analyzer returns `resolved` for that member
- **THEN** the suggestion is not resolved and the attempt is recorded as a re-evaluation failure

#### Scenario: Operator reply can still close the matter

- **GIVEN** a topic group with one member and a newer operator outbound message
- **WHEN** the analyzer returns `resolved` for that member
- **THEN** the suggestion is resolved

#### Scenario: Counterpart thanks after an owner reply closes the matter

- **GIVEN** suggestion 20 was sent, the operator replied in its source topic afterwards, and a later tick sees only the inbound `好的，謝謝`
- **WHEN** the analyzer returns `resolved` for suggestion 20
- **THEN** suggestion 20 is resolved

#### Scenario: Finished conversation after an automatic send is marked, not resolved

- **GIVEN** suggestion 30 had one automatic send, the operator has not spoken since, and a newer inbound message arrives
- **WHEN** the analyzer returns `resolved` for suggestion 30
- **THEN** suggestion 30 is not resolved, shows `對方已回覆，等你確認` and gets no further automatic send

### Requirement: Analysis prompts identify the owner

The initial analysis and re-evaluation prompts SHALL state that `outbound` records are the owner, for whom the advice is made, and `inbound` records are the other party; SHALL give the owner's display name, @username and aliases outside the untrusted block, sanitised; SHALL explain that `（@你）` and `（回覆你）` are confirmed by Telegram, that an alias mark is a text match to be read in context, and that names without a mark are only a hint; and SHALL give today's date in Asia/Taipei.

#### Scenario: Initial analysis prompt identifies the owner

- **GIVEN** the owner's display name is `Power`, username `power_tw`, and aliases `["Power 哥"]`
- **WHEN** an initial analysis prompt is built
- **THEN** it states that outbound records are the owner, lists `Power`, `@power_tw` and `Power 哥`, explains the marks, and gives today's date
