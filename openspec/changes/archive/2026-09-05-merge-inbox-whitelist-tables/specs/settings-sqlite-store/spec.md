## ADDED Requirements

### Requirement: Legacy DM/group whitelist storage migrates automatically

When the application opens a database whose whitelist storage still uses the legacy separate DM and group whitelist format, the system SHALL migrate all existing whitelist entries into the current whitelist storage without data loss, then remove the legacy storage. If the legacy storage contains the same chat id recorded under both DM and group kinds, the system SHALL treat this as inconsistent data, fail startup with an explicit error, and SHALL NOT silently choose one kind over the other or drop either entry.

#### Scenario: Legacy whitelist data migrates without loss

- **WHEN** the application opens a database that still has entries in the legacy DM and group whitelist storage
- **THEN** every chat id from both legacy collections is present in the current whitelist storage after the database is opened
- **AND** the legacy storage no longer exists

#### Scenario: Conflicting legacy whitelist entry blocks startup

- **WHEN** the application opens a database whose legacy storage records the same chat id under both the DM whitelist and the group whitelist
- **THEN** startup fails with an explicit error identifying the conflicting chat id
- **AND** no whitelist data is migrated or dropped

