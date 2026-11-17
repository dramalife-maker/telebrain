## ADDED Requirements

### Requirement: Token cleared when the connector URL changes

When `PATCH /api/todo-connectors/{id}` changes `url` and does not include `token`, the system SHALL clear the stored token. When the request includes `token`, the new token SHALL be stored with the new URL.

#### Scenario: URL change without token

- **GIVEN** a connector with URL `https://a.example/mcp` and a stored token
- **WHEN** the panel patches only `url` to `https://b.example/mcp`
- **THEN** the connector reports `token_set` false

#### Scenario: Same URL keeps token

- **GIVEN** a connector with a stored token
- **WHEN** the panel patches only its name
- **THEN** the connector still reports `token_set` true