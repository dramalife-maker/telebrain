## ADDED Requirements

### Requirement: Sixth scenario batch for project permissions, resume and catalog

The suite SHALL include tests that pass against the Rust executable, run twice, for the `task-project-routing` and `desktop-project-catalog` Requirements and the `/project list`, `/project add`, `/project writable` and `/project remove` commands listed in the `contract-tests-batch6` proposal. Each test SHALL name the capability and Requirement or command it verifies and SHALL follow the scenarios written in `openspec/specs` and the Rust replies. The fake agent SHALL be able to send scripted permission requests with a given kind and title and record the decision it receives. The first to fifth batches SHALL keep passing against the Rust executable.

#### Scenario: Read-only project denies write

- **GIVEN** a topic session bound to a project with `writable` false
- **WHEN** the fake agent requests permission for a non-whitelisted `edit` action
- **THEN** the fake agent receives a rejection and an audit log entry is recorded

#### Scenario: Read-only project allows execute

- **GIVEN** a topic session bound to a project with `writable` false
- **WHEN** the fake agent requests permission for a non-whitelisted `execute` action
- **THEN** the fake agent receives an approval

#### Scenario: Resume uses the persisted project path

- **GIVEN** a stored topic session bound to project `alpha`, after which the executable is restarted
- **WHEN** a message arrives in that topic
- **THEN** the fake agent receives `session/resume` with the working directory of `alpha`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to sixth batch test passes both times
