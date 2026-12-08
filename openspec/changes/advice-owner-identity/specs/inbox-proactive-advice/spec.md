## ADDED Requirements

### Requirement: Owner aliases widen group capture

The setting `inbox.owner_aliases` SHALL hold up to 10 names others call the owner, each 2 to 20 characters after trimming, de-duplicated case-insensitively; saving a value that breaks these limits SHALL be refused naming the offending entry. In a whitelisted group, a message from someone else whose text contains any alias, compared case-insensitively, SHALL be captured as if it mentioned the owner. The settings page SHALL show the field with a warning to list only distinctive names.

#### Scenario: Message naming the owner is captured

- **GIVEN** `inbox.owner_aliases` is `["Power"]` and group -100 is whitelisted
- **WHEN** someone else writes `power 那邊要重做 mock` in group -100 without mentioning or replying to the owner
- **THEN** the message is captured
- **AND** a message in that group that contains no alias, mention or reply is not captured

#### Scenario: Too many aliases are refused

- **WHEN** the owner saves 11 aliases
- **THEN** the save is refused and the stored aliases are unchanged

### Requirement: Snapshot lines mark messages addressed to the owner

A captured message from someone else SHALL store, when it applies, whether it mentions the owner, replies to the owner, or contains an alias (with the alias), preferring mention over reply over alias; earlier records SHALL stay readable without it. Snapshot lines SHALL mark such messages with `（@你）`, `（回覆你）` or `（提到你：<alias>）`; when another sender in the same chat among the snapshot's records has a name containing that alias, the alias mark SHALL read `（提到「<alias>」，群組裡有同名的人）`.

#### Scenario: Marks in the snapshot

- **GIVEN** records from Paul that mention the owner, reply to the owner, and contain the alias `Power`
- **WHEN** the snapshot is built
- **THEN** their lines carry `（@你）`, `（回覆你）` and `（提到你：Power）`

#### Scenario: Same-name sender makes the alias uncertain

- **GIVEN** a sender named `Power Lin` also wrote in the chat
- **WHEN** a line containing the alias `Power` is formatted
- **THEN** it carries `（提到「Power」，群組裡有同名的人）`

### Requirement: Analysis prompts identify the owner

The initial analysis, re-evaluation and automatic question prompts SHALL state that `outbound` records are the owner, for whom the advice is made, and `inbound` records are the other party; SHALL give the owner's display name, @username and aliases outside the untrusted block, sanitised; SHALL explain that `（@你）` and `（回覆你）` are confirmed by Telegram, that an alias mark is a text match to be read in context, and that names without a mark are only a hint; and SHALL give today's date in Asia/Taipei.

#### Scenario: Initial analysis prompt identifies the owner

- **GIVEN** the owner's display name is `Power`, username `power_tw`, and aliases `["Power 哥"]`
- **WHEN** an initial analysis prompt is built
- **THEN** it states that outbound records are the owner, lists `Power`, `@power_tw` and `Power 哥`, explains the marks, and gives today's date