## ADDED Requirements

### Requirement: Provider saves never fail with a server error

A settings save that swaps the names of two existing providers SHALL succeed and store both new names. A save that names a provider id that does not exist, or that gives two providers the same name, SHALL be rejected with HTTP 400 and a field error, and stored settings SHALL be unchanged. Provider saves SHALL NOT return HTTP 500 for these inputs.

#### Scenario: Swap two provider names

- **GIVEN** providers `A` (id 6) and `B` (id 7)
- **WHEN** a save renames id 6 to `B` and id 7 to `A`
- **THEN** the save succeeds and id 6 is named `B` and id 7 is named `A`

#### Scenario: Duplicate names in one save

- **WHEN** a save gives two providers the name `Claude Code`
- **THEN** the save is rejected with HTTP 400 naming the duplicate and nothing is stored
