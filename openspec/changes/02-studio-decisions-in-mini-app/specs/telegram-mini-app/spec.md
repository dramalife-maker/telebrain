## ADDED Requirements

### Requirement: Mini App serves studio decisions

The Mini App listener SHALL additionally serve `GET /mini/api/studio-decisions`, `GET /mini/api/studio-decisions/:id` and `POST /mini/api/studio-decisions/:id/answer`, each with the same handler and behavior as its console `/api/` counterpart, behind the Mini App token and under the limits of the other routes. It SHALL serve no other studio route. The route allowlist test SHALL include the three.

#### Scenario: Decision is answered through the Mini App

- **GIVEN** a valid Mini App token and waiting decision `501`
- **WHEN** `POST /mini/api/studio-decisions/501/answer` is requested with `{"option": 0}`
- **THEN** the decision is answered as through the console route

#### Scenario: Other studio routes do not exist

- **GIVEN** a valid Mini App token
- **WHEN** `GET /mini/api/studios`, `POST /mini/api/studio-tasks/12/messages` or `POST /mini/api/studio-tasks/12/stop` is requested with it
- **THEN** the answer is 404
