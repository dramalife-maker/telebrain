## ADDED Requirements

### Requirement: Agent chat inputs share one composer

Every input where the owner writes to an AI agent SHALL use one shared composer: the studio conversation with the PM, the task page message to its worker, the inbox advice discussion in the control panel and the advice discussion in the Mini App. Its behaviour SHALL live in one script under `views/js/shared/` that both `views/index.html` and `views/mini/index.html` load in the same order as the other shared files, that reads no page state and calls no API. The control panel and the Mini App SHALL each style it with the same class names. Each page SHALL keep its own send action and its own extra buttons; the composer SHALL NOT change what is sent or where. `docs/design/frontend.md` SHALL list it in the table of shared components.

#### Scenario: Four inputs use the composer

- **WHEN** the studio conversation, a task page, an advice discussion in the control panel and an advice discussion in the Mini App are open
- **THEN** each of their message inputs is a `textarea` inside an element with the shared composer class
- **AND** none of them is an `<input type="text">`

### Requirement: Composer is one bar that grows with its text

The composer SHALL be one rounded bar with no visible resize handle. With one line of text, the text and the buttons SHALL sit in one row, the buttons at the right end. When the text has more than one line, the text SHALL take the full width and grow upwards, and the buttons SHALL move to a row of their own under it, still at the right end. The text area SHALL grow with its content up to 40% of the viewport height in the control panel, 25% at 800px wide or less and in the Mini App, and scroll inside beyond that. Emptying the text, including after a send, SHALL bring it back to one row. The send button SHALL be a rounded square with the accent background that shows only the send icon and has the label `送出`; a stop button, where the page has one, SHALL sit beside it in the same row. A command menu, error line or hint line SHALL stay outside the bar.

#### Scenario: One line stays in one row

- **WHEN** the owner types `11` in the studio conversation input at 1440px wide
- **THEN** the text area and the send button are in the same row
- **AND** the bar is no taller than one line of text plus its padding

#### Scenario: A new line moves the buttons down

- **WHEN** the owner types `11`, presses Shift+Enter and types `222`
- **THEN** the text area shows two lines and the send button is below the text, at the right end
- **AND** nothing is sent

#### Scenario: Long text scrolls inside

- **WHEN** the owner pastes 80 lines into the task page input at 1440px wide
- **THEN** the text area is no taller than 40% of the viewport and scrolls inside
- **AND** the page has no horizontal overflow at 1440px and 390px

#### Scenario: Sending brings back one row

- **WHEN** the owner sends a two-line message
- **THEN** the input is empty and the text area and the send button are in one row again

### Requirement: Enter sends and Shift+Enter adds a line

In every composer, Enter SHALL submit the message and Shift+Enter SHALL insert a new line. An Enter that confirms an input method composition (`isComposing`, or key code 229) SHALL NOT submit. Enter in an empty or whitespace-only input SHALL send nothing. While a page's send is disabled, Enter SHALL send nothing.

#### Scenario: Enter while choosing a character does not send

- **WHEN** the owner presses Enter to confirm a Zhuyin character in the Mini App advice discussion
- **THEN** nothing is sent and the character stays in the input

#### Scenario: Enter sends in the advice discussion

- **WHEN** the owner types `改短一點` in the control panel advice discussion and presses Enter
- **THEN** one message `改短一點` is sent and the input is empty
