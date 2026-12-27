## ADDED Requirements

### Requirement: Mini App studio tab

The Mini App SHALL have a tab `工作室` after `收件匣` that lists the waiting studio decisions, the one asked first at the top, each with the studio's name, the task title, the question and how long it has waited, and SHALL show their number on the tab while any waits. With none it SHALL show `沒有在等你的決定`. Opening one SHALL show the studio, the task title, the question, every option with its description, a field for the owner's own words, and the task's text and steps folded. Choosing an option SHALL only select it; `送出決定` SHALL send the selected option or, when the field holds text, that text, and SHALL be disabled while there is neither. Selecting an option SHALL clear the field and writing in the field SHALL clear the selection. After a successful answer the Mini App SHALL return to the list without that decision. When a decision was already handled, on opening or on sending, it SHALL show `這項決定已經處理過了` and the current list. When sending fails for another reason the choice and the text SHALL stay. The tab SHALL offer no other studio action.

#### Scenario: Decide with an option

- **GIVEN** decisions `501` and `502` wait
- **WHEN** the owner opens `501`, selects `產品近照` and presses `送出決定`
- **THEN** the answer is sent once, the list shows only `502` and the tab shows `1`

#### Scenario: Decide in own words

- **WHEN** the owner opens `501`, selects `產品近照` and then writes `用店面外觀，但裁成直的`
- **THEN** no option is selected, and `送出決定` sends that text

#### Scenario: Someone answered first

- **GIVEN** the detail of decision `501` is open and it was answered in the control panel
- **WHEN** the owner presses `送出決定`
- **THEN** `這項決定已經處理過了` is shown and the list no longer has `501`

#### Scenario: Selecting is not sending

- **WHEN** the owner taps an option and leaves with the BackButton
- **THEN** no answer is sent and the decision still waits

## MODIFIED Requirements

### Requirement: Mini App navigation and refresh

Opening a detail page or sheet SHALL show the Telegram BackButton, which returns to the previous view. Returning the page to the foreground SHALL reload the current tab. Successful complete and save actions SHALL trigger success haptic feedback. A 429 answer SHALL show `操作太頻繁，稍後再試`. The current tab, Advice and studio decision SHALL be kept in the URL hash, never the token. When the page is opened with the query parameter `open`, the Mini App SHALL start at the place it names instead of the default tab: `studio` for the studio tab, `studio/<id>` for that decision; any other value SHALL be ignored.

#### Scenario: Back button closes the detail

- **GIVEN** an Advice detail is open
- **WHEN** the Telegram BackButton is pressed
- **THEN** the inbox list is shown and the BackButton is hidden

#### Scenario: Notice button opens a decision

- **GIVEN** decision `501` waits
- **WHEN** the Mini App is opened with `?open=studio/501`
- **THEN** the studio tab is current and the detail of decision `501` is shown, with the BackButton leading to the list

#### Scenario: Unknown open value

- **WHEN** the Mini App is opened with `?open=settings`
- **THEN** it starts at the default tab
