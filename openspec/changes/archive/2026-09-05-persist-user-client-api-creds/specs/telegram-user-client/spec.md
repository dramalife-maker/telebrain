## ADDED Requirements

### Requirement: Login success persists API credentials for reopen

When desktop settings login completes successfully, the system SHALL persist the `api_id` and `api_hash` used in that flow into SQLite-backed inbox/user-client settings so a later restart can reopen or re-authenticate without requiring the operator to type those values again. Status responses SHALL continue to omit raw session secrets and SHALL omit raw `api_hash`.

#### Scenario: Authorized login writes credentials

- **WHEN** user-client login reaches the authorized step
- **THEN** settings retain the api_id used for that login
- **THEN** settings retain the api_hash server-side for later use
- **THEN** status JSON does not include the raw api_hash or session payload
