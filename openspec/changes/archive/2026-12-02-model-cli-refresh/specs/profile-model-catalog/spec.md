## ADDED Requirements

### Requirement: CLI-backed profiles refresh their model lists from the CLI

For the `cursor`, `codex` and `agy` profiles, the console SHALL read the model list by running the profile's CLI listing command with the command and environment variables of the profile's default provider, through the agent launch path and its argument safety check, with a timeout: `codex debug models` for codex, the Cursor agent model listing for cursor, and `agy models` for agy. A successful read SHALL replace the profile's `source = cli` rows by the upsert-and-prune rule. A failed read (process error, timeout or unparsable output) SHALL keep the stored rows unchanged and SHALL return a `notice` that names the failure without secrets. Concurrent refreshes of one profile SHALL run the CLI only once.

#### Scenario: Codex refresh succeeds

- **GIVEN** a fake codex CLI whose `debug models` output lists models `gpt-a` and `gpt-b`
- **WHEN** a client requests `GET /api/models?profile=codex&refresh=1`
- **THEN** the response lists `gpt-a` and `gpt-b` with `source` `cli` and `notice` null

#### Scenario: Refresh failure keeps the cache

- **GIVEN** `codex` has cli rows from a previous refresh and the CLI now exits with an error
- **WHEN** a client requests a refresh
- **THEN** the stored rows and their `enabled` values are unchanged and `notice` explains that the refresh failed

#### Scenario: Empty cache triggers one refresh

- **GIVEN** `agy` has no stored models
- **WHEN** a client requests `GET /api/models?profile=agy`
- **THEN** the console runs `agy models` once and returns the parsed models
