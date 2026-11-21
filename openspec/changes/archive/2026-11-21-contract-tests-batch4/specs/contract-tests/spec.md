## ADDED Requirements

### Requirement: Fourth scenario batch for topic, project and system prompt commands

The suite SHALL include tests that pass against the Rust executable, run twice, for every Requirement of `close-topic-command`, `switch-project` and `session-system-prompt`, and for these `task-project-routing` Requirements: "/task extracts a matching project and a condensed title from free text", "Unmatched or failed extraction falls back to pre-existing /task behavior", "A matched project determines the new session's working directory and is persisted", "/task auto-executes the original description in the newly opened session", "/task can select which agent executes the new topic's session" and "An invalid or disabled --agent name is rejected without opening a topic". Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. The fake Bot API, fake agent and harness SHALL be extended only as needed to drive and observe these scenarios, such as creating and closing forum topics, configuring enabled projects, scripting the `/task` extraction reply and recording each session's working directory. The first to third batches SHALL keep passing against the Rust executable.

#### Scenario: /task opens a project topic and runs the description

- **GIVEN** an enabled project `alpha` and a fake agent that extracts project `alpha` and title `修登入`
- **WHEN** the admin sends `/task 幫 alpha 修登入頁的錯誤`
- **THEN** the fake Bot API receives a forum topic creation titled with `修登入`
- **AND** a new agent session opens with the working directory of `alpha` and receives the original description

#### Scenario: /close refuses the home thread

- **GIVEN** a configured home thread
- **WHEN** the admin sends `/close` in the home thread
- **THEN** the topic is not closed and the reply matches the Rust refusal text

#### Scenario: /project switch keeps the agent

- **GIVEN** a topic session on agent `a1` bound to project `alpha`
- **WHEN** the admin sends `/project switch beta`
- **THEN** the session is bound to `beta` and still uses agent `a1`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to fourth batch test passes both times
