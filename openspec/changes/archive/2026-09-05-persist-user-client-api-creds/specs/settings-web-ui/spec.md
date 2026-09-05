## ADDED Requirements

### Requirement: Settings page prefills stored user-client API credentials

When SQLite-backed settings already contain user-client `api_id` and `api_hash`, the settings page login section SHALL prefill `api_id` on load and SHALL present `api_hash` in a masked or already-set form so a save or re-login can keep the stored hash without requiring the operator to retype it. The page SHALL NOT display the raw session secret.

#### Scenario: Prefill api_id after prior login

- **WHEN** settings contain a stored user-client api_id
- **AND** the operator opens the settings inbox/user-client section
- **THEN** the api_id field is populated from settings

#### Scenario: Masked api_hash keeps prior value on login start

- **WHEN** settings contain a stored user-client api_hash
- **AND** the operator starts login without typing a new hash
- **THEN** the login flow uses the previously stored api_hash
