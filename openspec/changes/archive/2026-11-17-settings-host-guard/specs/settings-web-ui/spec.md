## ADDED Requirements

### Requirement: Loopback host check for settings APIs

Every request handled by the settings router, including the console APIs under `/api/` and `/settings/api/`, SHALL be rejected with HTTP 403 unless its `Host` header names `127.0.0.1`, `localhost` or `[::1]`, with or without a port, compared case-insensitively. A request without a `Host` header SHALL be rejected. This check SHALL apply in addition to the existing same-origin check and in both setup mode and normal mode.

#### Scenario: Rebinding host is rejected

- **WHEN** a request to `GET /api/todo-connectors` carries `Host: evil.example:8766` and `Origin: http://evil.example:8766`
- **THEN** the response is HTTP 403

#### Scenario: Loopback host is accepted

- **WHEN** a request carries `Host: 127.0.0.1:8766` and `Origin: http://127.0.0.1:8766`
- **THEN** the request is handled normally