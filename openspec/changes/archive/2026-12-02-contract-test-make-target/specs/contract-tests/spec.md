## ADDED Requirements

### Requirement: make contract-test builds and runs the suite

`make contract-test` SHALL build the executable with the workspace settings and then run the contract tests with `GOWORK=off` against that executable, so that one command runs the whole suite from a clean checkout.

#### Scenario: One command runs the suite

- **WHEN** `make contract-test` runs in the repository root
- **THEN** the build succeeds and the contract tests run against `telebrain.exe` built by that command
