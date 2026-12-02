## ADDED Requirements

### Requirement: Extra facts and questions are trimmed instead of failing the batch

When an advice analysis result has more than five `facts` or more than five `questions`, the analyzer SHALL keep the first five items of that list, drop the rest, log a warning naming the batch, the list and its original count without the item text, and then apply the remaining validation rules. The analysis prompt SHALL state that `facts` and `questions` each hold at most five items.

#### Scenario: Six facts

- **GIVEN** an analyzer answer with decision `suggest`, valid summary and next step, and six facts
- **WHEN** the batch is analyzed
- **THEN** the suggestion is stored with the first five facts and a warning is logged with the original count 6

#### Scenario: Other rules still apply after trimming

- **GIVEN** an analyzer answer with six facts and a total text length above the limit after trimming
- **WHEN** the batch is analyzed
- **THEN** the batch fails with the length error
