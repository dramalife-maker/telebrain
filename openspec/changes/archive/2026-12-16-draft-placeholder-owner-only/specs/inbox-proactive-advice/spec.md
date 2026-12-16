## MODIFIED Requirements

### Requirement: Explicit Advice language and evidence boundaries

The Advice prompt SHALL explicitly request Traditional Chinese for summary, facts, questions, and next_step. It SHALL request reply_draft in the original conversation language, preserve proper nouns, and retain the existing JSON schema and tool restrictions. It SHALL distinguish captured message text from unfetched linked documents and SHALL NOT claim to have read linked content absent from the input. The analysis prompt and both re-evaluation prompts SHALL tell the analyzer not to guess, in reply_draft, information the messages do not give (a date, time, number, price, name or link) and to write it as a placeholder that starts with `[請填入`, has no `]` inside and ends with `]`, giving `[請填入日期]` as the example. They SHALL ask for a placeholder only where the owner is the one who has to supply the information, and SHALL say that a draft that asks the other side for it holds the question only, without a placeholder.

#### Scenario: English conversation with a link

- **WHEN** captured English messages contain a spreadsheet URL but no spreadsheet contents
- **THEN** the prompt requires Traditional Chinese analysis and an English draft when drafting is useful
- **AND** it forbids treating the spreadsheet contents as known facts

#### Scenario: Draft prompts ask for placeholders

- **WHEN** the analysis prompt, a single re-evaluation prompt and a topic group re-evaluation prompt are built
- **THEN** each tells the analyzer not to guess missing information in reply_draft and gives `[請填入日期]` as the placeholder
- **AND** the example is one placeholder as the console counts them

#### Scenario: Draft prompts keep placeholders to what the owner supplies

- **WHEN** the analysis prompt, a single re-evaluation prompt and a topic group re-evaluation prompt are built
- **THEN** each asks for a placeholder only when the owner has to supply the information
- **AND** each says that a question to the other side is written without a placeholder
