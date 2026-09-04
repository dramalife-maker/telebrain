## ADDED Requirements

### Requirement: Built-in brain briefing default is readable by Settings

The system SHALL expose the same built-in default brain briefing template used for session assembly as a read-only value on the settings config GET response under `defaults.brain_briefing`. That value SHALL include the `{{agents}}` placeholder. Settings save (PUT) SHALL NOT persist `defaults` as part of `app_settings`.

#### Scenario: Config GET includes default briefing text

- **WHEN** an operator requests the settings config
- **THEN** the response includes `defaults.brain_briefing` equal to the built-in default template string used when `brain_briefing` is null

#### Scenario: PUT ignores defaults payload

- **WHEN** settings are saved with or without a `defaults` object in the request body
- **THEN** persistence of `app_settings.brain_briefing` depends only on `brain.briefing`
