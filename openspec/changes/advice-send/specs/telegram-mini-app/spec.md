## ADDED Requirements

### Requirement: Mini App can send Advice messages

The Mini App listener SHALL additionally serve `POST /mini/api/inbox/advice/:id/send` with the same handler and behavior as the console route, behind the Mini App token, limited to 10 requests per minute per token like the routes that start AI work. The route allowlist test SHALL include it.

#### Scenario: Send route is allowlisted and rate limited

- **GIVEN** a valid Mini App token
- **WHEN** `POST /mini/api/inbox/advice/215/send` is called 11 times within one minute
- **THEN** the first calls reach the send handler and the eleventh answers 429
