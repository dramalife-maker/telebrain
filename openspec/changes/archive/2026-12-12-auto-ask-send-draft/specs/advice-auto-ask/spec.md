## MODIFIED Requirements

### Requirement: Eligibility for an automatic question

An Advice SHALL be eligible only when it is sent, not dismissed or resolved, of kind `action`, has never been added to todos and has no memory saved from it (regardless of later re-evaluation; manual sending stays available), has a non-blank reply draft containing at least one question mark, has fewer than 3 automatic sends (counted from outbound rows with origin `auto` and status `sent`), whose latest counterpart message is not marked as from a bot and whose inputs contain no message starting with `（助理代問）` or `（助理代回）`, has not been attempted for its current content fingerprint, its current content is more than 10 minutes old (the later of its send time and its last re-evaluation update), and since then the owner has neither acted on it (dismiss, add to todos, save memo, change kind, adopt or keep a proposal, discussion message, manual send) nor spoken in its source chat other than through automatic sends. At most one Advice SHALL be handled per tick, lowest id first.

#### Scenario: Draft without a question is not sent

- **GIVEN** an otherwise eligible Advice whose reply draft has no question mark
- **WHEN** the tick runs
- **THEN** the Advice is not asked

#### Scenario: Owner acted, so no automatic question

- **GIVEN** an Advice whose content is 15 minutes old and the owner sent a discussion message 5 minutes ago
- **WHEN** the tick runs
- **THEN** the Advice is not asked

#### Scenario: Advice added to todos is never auto-asked

- **GIVEN** an Advice added to todos yesterday whose content was re-evaluated 15 minutes ago with new questions
- **WHEN** the tick runs
- **THEN** the Advice is not asked
- **AND** the owner can still send a question manually with `代問`

#### Scenario: Advice with a saved memory is never auto-asked

- **GIVEN** an eligible-looking Advice from which memory 233 was saved
- **WHEN** the tick runs
- **THEN** the Advice is not asked

#### Scenario: Too early

- **GIVEN** an eligible Advice whose content is 9 minutes old
- **WHEN** the tick runs
- **THEN** nothing is sent

### Requirement: Automatic question is sent with limits

Right before sending the system SHALL re-read `features.advice_auto_ask` and record a `rejected` row with reason `paused` instead of sending when it is off. A passing reply draft SHALL be sent from the owner's account to the Advice source chat (and topic) replying to the counterpart's latest input message, with the text `（助理代回）` followed by the draft, recorded as an outbound row with origin `auto` and status `sent`, and SHALL increase the Advice automatic count. Sending SHALL be skipped while any limit is reached: 3 automatic sends per Advice, 50 automatic sends per Taiwan day, 6 per chat in the last 60 minutes, or less than 60 seconds since the previous automatic send.

#### Scenario: Successful automatic question

- **GIVEN** an eligible Advice 215 from `業務群` whose reply draft `想確認一下，這次需要報價的數量大約多少呢？` passes the checks
- **WHEN** the tick runs
- **THEN** `（助理代回）想確認一下，這次需要報價的數量大約多少呢？` is sent to `業務群` as a reply to the counterpart's latest message
- **AND** Advice 215 shows `已代回 1/3`

#### Scenario: Daily limit stops sending

- **GIVEN** 50 automatic sends already happened today
- **WHEN** another eligible Advice is due
- **THEN** nothing is sent and its content is not marked attempted

### Requirement: Automatic questions are visible on the Advice

`GET /api/inbox` SHALL include each Advice's automatic send count; the console and Mini App SHALL show `已代回 n/3` on Advice with a positive count, and the discussion SHALL list automatic sends as `助理代回` and rejected attempts as `未自動送出：<原因>`.

#### Scenario: Card shows the automatic count

- **GIVEN** Advice 215 has one automatic send
- **WHEN** the owner opens it on the desktop or the phone
- **THEN** the heading shows `已代回 1/3` and the discussion lists the `助理代回` entry

## REMOVED Requirements

### Requirement: Question is rewritten in isolation and strictly checked

**Reason**: 擁有者 2026-12-11 決定自動詢問改送建議分析的回覆草稿，不再另外重寫一句問句。

**Migration**: 由「Reply draft is strictly checked before an automatic send」取代。

## ADDED Requirements
### Requirement: Drafts that may be sent automatically see only their own chat

When the source chat of an advice batch allows automatic asking, the prompts that write or update its reply draft (initial analysis, re-evaluation and group re-evaluation) SHALL contain, besides the batch's own input and the owner's own blocks (owner identity, habits), only suggestions from the same source chat; open or recently dismissed suggestions of other chats SHALL NOT be included, so such batches are never marked duplicates of another chat's suggestion. Chats that do not allow automatic asking SHALL keep the current prompts. An advice SHALL be sent automatically only when its initial analysis ran under this restriction; re-evaluation keeps that status but never grants it, because it reads the stored result, and adopting a proposal that replaces the content removes it. An advice first analysed before the restriction applied (before this change, or before its chat allowed automatic asking) SHALL never be sent automatically.

#### Scenario: Other chats' suggestions are left out

- **GIVEN** chat -100 allows automatic asking and chat -200 has open suggestion A-30
- **WHEN** a batch from chat -100 is analysed
- **THEN** the analysis prompt does not contain A-30 or any text from chat -200

#### Scenario: Draft written before the restriction is not sent

- **GIVEN** advice A-40 was analysed while its chat did not allow automatic asking, and the chat now allows it
- **WHEN** the tick runs
- **THEN** A-40 is not sent automatically
- **AND** it is still not sent after a re-evaluation updates its draft

#### Scenario: Chats without automatic asking are unchanged

- **GIVEN** chat -300 does not allow automatic asking
- **WHEN** a batch from chat -300 is analysed
- **THEN** the prompt lists open suggestions of all chats as before


### Requirement: Reply draft is strictly checked before an automatic send

For an eligible Advice the system SHALL first record its current content fingerprint as attempted, then check its current reply draft. After NFKC normalisation and trimming the draft SHALL be 1 to 500 characters, SHALL contain at least one question mark, and SHALL contain no URL or domain link, no `@` handle or email address, no more than 4 Arabic digits in the whole draft (at most two calendar dates written as year-month-day or times HH:MM are not counted), no run of 4 or more numerals where Chinese numerals and adjacent Arabic digits count together, no domain or email once spaces are removed, full-width and ideographic full stops read as dots, and `(at)` or `(dot)` forms read as `@` and `.`, no money amount (a currency symbol or currency word, such as 元, 塊, 萬, 美元, 円, USD, USDT or bucks, next to an Arabic or Chinese number; 萬一 and 千萬 used as adverbs are allowed), and no unfilled placeholder such as `[請填入…]`. Line breaks, Latin letters and numbers of up to 4 digits SHALL be allowed. A draft that fails SHALL be recorded as an outbound row with origin `auto` and status `rejected` with a reason code, SHALL NOT be sent, and SHALL be notified to the owner immediately once; logs SHALL NOT contain the text. No separate question SHALL be generated.

#### Scenario: Phone number is rejected

- **GIVEN** an eligible Advice whose draft is `方便留個電話嗎？我的是 0912-345-678`
- **WHEN** the tick runs
- **THEN** nothing is sent, a `rejected` outbound row with reason `long_number` is stored, and the owner is notified once

#### Scenario: Multi-line draft with a date passes

- **GIVEN** an eligible Advice whose draft is two lines mentioning `12/11` and asking `這樣排可以嗎？`
- **WHEN** the tick runs
- **THEN** `（助理代回）` followed by the draft is sent

##### Example: draft checks

| draft | result |
| ----- | ------ |
| 收到，想確認新版要以哪份規格為準？ | pass |
| 好的，我這邊先處理 | reject (no_question) |
| 請看 example.com 可以嗎？ | reject (link) |
| ＠Ben 數量多少？ | reject (handle) |
| 預算是 NT 500 嗎？ | reject (money) |
| 帳號 1234 5678 對嗎？ | reject (long_number) |
| v0.31 這版可以嗎？ | pass |
| 2026-12-11 方便開會嗎？ | pass |
| 時間是 [請填入時間] 可以嗎？ | reject (placeholder) |

### Requirement: Advice with automatic sends is not auto-resolved

When an Advice has at least one automatic send, re-evaluation SHALL NOT mark it resolved. When re-evaluation finds the conversation finished, the Advice SHALL stop being eligible for automatic sends and SHALL show `對方已回覆，等你確認` on the console and Mini App until the owner acts on it. Other ways of resolving an Advice SHALL NOT change.

#### Scenario: Finished conversation stays in the inbox

- **GIVEN** Advice 215 had one automatic send and the counterpart replied `好的，那麻煩你週五前給我`
- **WHEN** re-evaluation judges the conversation finished
- **THEN** Advice 215 is still listed by `GET /api/inbox` and shows `對方已回覆，等你確認`
- **AND** no further automatic send happens for it