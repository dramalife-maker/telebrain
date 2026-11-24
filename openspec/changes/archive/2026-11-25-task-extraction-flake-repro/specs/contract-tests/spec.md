## ADDED Requirements

### Requirement: Task extraction fallback is verified deterministically

The suite SHALL include a deterministic test that reproduces the timing which made `Test_Task_ExtractionFallback` fail intermittently, by controlling fake agent delays or fake Bot API message order, and that test SHALL fail before the fix and pass after it. When `Test_Task_ExtractionFallback` fails, it SHALL print the ordered requests received by the fake Bot API and the prompts received by the fake agent.

#### Scenario: Reproduced timing

- **GIVEN** the fake services are scripted to produce the identified ordering
- **WHEN** the deterministic test runs before the fix
- **THEN** it fails every time, and after the fix it passes every time
