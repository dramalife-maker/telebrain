## ADDED Requirements

### Requirement: Advice has a short title

An initial analysis `suggest` result SHALL include `title`, a Traditional Chinese phrase naming the matter; a missing or blank title SHALL be invalid output, and a title longer than 20 characters after trimming SHALL be cut to 20 characters with a warning logged. `skip` and `duplicate` results SHALL have no title. A re-evaluation `update` and a discussion proposal MAY give a new title under the same length rule; a missing or blank title SHALL keep the stored one, and the re-evaluation prompt SHALL ask to keep the current title unless the matter has turned into another one. The displayed title of an Advice SHALL be its title, or its summary when it has none; the console list and detail heading, the Mini App list and detail heading, the first line of the Telegram Advice notification, and the default memo title SHALL use the displayed title, while the summary SHALL stay in the body. Existing rows SHALL NOT be rewritten.

#### Scenario: New Advice shows its title

- **GIVEN** the analyzer returns suggest with title `Paul 要新版 mock` and a two-sentence summary
- **WHEN** the Advice is delivered and listed
- **THEN** the Telegram notification starts with `💡 [Inbox 建議 #<id>] Paul 要新版 mock` and still contains `摘要：` with the summary
- **AND** the console and Mini App lists show `Paul 要新版 mock`, and the detail page shows the title as heading and the summary in the body

#### Scenario: Update without a title keeps the title

- **GIVEN** Advice 20 has title `Paul 要新版 mock`
- **WHEN** a re-evaluation returns `update` with a new summary and no title
- **THEN** Advice 20 keeps the title `Paul 要新版 mock` and shows the new summary

#### Scenario: Long title is cut

- **WHEN** the analyzer returns a suggest whose title is 30 characters
- **THEN** the stored title is its first 20 characters and a warning is logged

#### Scenario: Old Advice without a title shows its summary

- **GIVEN** Advice 15 was stored before titles existed
- **WHEN** it is listed
- **THEN** the API returns its summary as `title` and the stored row is unchanged