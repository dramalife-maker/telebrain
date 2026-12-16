## ADDED Requirements

### Requirement: Initial analysis prompt layout

The instruction part of the initial analysis prompt SHALL come in six sections in this order: role, security rules, how to decide, field rules, examples, and output format; the open suggestion list, the skipped list, the owner block, the owner habits and the untrusted messages SHALL follow it. The security section SHALL hold only the untrusted-input rule, the rule on unread linked documents and the rule that facts are grounded in the provided text. The field rules SHALL state that `kind` is `action` for skip and duplicate results, and SHALL give a length for each text field (title 20, summary 150, each fact 150, each question 100, next_step 150, reply_draft 800 characters, plus the memo limits) instead of a total. The examples SHALL be invented conversations, SHALL say they only show the shape and must not be copied, and SHALL include a skip, an fyi and an action result, each of which passes the analysis validation; the action example SHALL show a placeholder the owner fills in.

#### Scenario: Sections in order

- **WHEN** the initial analysis prompt is built with empty lists
- **THEN** the role, security rules, how to decide, field rules, examples and output format sections appear in that order before the untrusted messages
- **AND** the prompt gives field lengths and no total character count

#### Scenario: Examples are valid results

- **WHEN** each example result of the initial analysis prompt is parsed and validated
- **THEN** all three pass, and they are a skip, an fyi and an action result in that order
- **AND** the action example's reply_draft holds `[請填入日期]`
