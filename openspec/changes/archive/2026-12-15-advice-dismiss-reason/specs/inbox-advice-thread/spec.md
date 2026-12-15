## MODIFIED Requirements

### Requirement: Brain dismisses advice on request

MCP SHALL expose `inbox_advice_dismiss` with `advice_id` and a required `reason` of `handled` (the operator says the matter is already handled or answered elsewhere) or `not_needed` (the operator says it needs no handling), applying the same dismissal as the console dismiss action with that reason so that the advice leaves the Inbox listing and remains restorable. On success it SHALL return `已將建議 #<id> 標為已處理，可在收件匣的「已略過」還原。` or `已將建議 #<id> 標為不需要，可在收件匣的「已略過」還原。`. Without a `reason`, or with another value, it SHALL return `錯誤：請指定 reason：handled（已處理）或 not_needed（不需要）。`. For an unknown id it SHALL return `錯誤：找不到建議 #<id>。` and for an advice that is not sent, already dismissed, or resolved it SHALL return `錯誤：建議 #<id> 目前無法略過。`, changing nothing in any error case. The tool description and the external reference note given to the brain for an advice discussion message SHALL state that when the operator explicitly asks to skip the advice, not handle it, or not record it as a todo, the brain SHALL call `inbox_advice_dismiss` for that advice id with `handled` when the operator says it is already done or answered elsewhere and `not_needed` when the operator says it needs no handling, SHALL ask the operator first when the words do not tell which, and SHALL NOT claim the advice was skipped unless the call succeeded.

#### Scenario: Operator asks to skip

- **GIVEN** advice 74 is sent and listed in the Inbox
- **WHEN** the brain calls `inbox_advice_dismiss` with advice id 74 and reason `not_needed`
- **THEN** the result is `已將建議 #74 標為不需要，可在收件匣的「已略過」還原。`
- **AND** `GET /api/inbox` no longer lists advice 74

#### Scenario: Operator says it is already handled

- **GIVEN** advice 74 is sent and listed in the Inbox
- **WHEN** the brain calls `inbox_advice_dismiss` with advice id 74 and reason `handled`
- **THEN** the result is `已將建議 #74 標為已處理，可在收件匣的「已略過」還原。` and the dismissal records the reason `handled`

#### Scenario: Missing reason

- **WHEN** the brain calls `inbox_advice_dismiss` with advice id 74 and no reason
- **THEN** the result is `錯誤：請指定 reason：handled（已處理）或 not_needed（不需要）。` and advice 74 is still listed

#### Scenario: Dismissed advice can be restored

- **GIVEN** advice 74 was dismissed through `inbox_advice_dismiss`
- **WHEN** the panel restores advice 74
- **THEN** `GET /api/inbox` lists advice 74 again

#### Scenario: Already dismissed advice

- **GIVEN** advice 74 is already dismissed
- **WHEN** the brain calls `inbox_advice_dismiss` with advice id 74 and reason `handled`
- **THEN** the result is `錯誤：建議 #74 目前無法略過。` and nothing changes

#### Scenario: Discussion note explains how to skip

- **WHEN** the operator replies to the home notification of advice 74
- **THEN** the external reference note for that turn names `inbox_advice_dismiss`, the two reasons and when to use each, the rule to ask when unsure, and the rule not to claim a skip without a successful call
