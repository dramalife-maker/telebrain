## MODIFIED Requirements

### Requirement: Update check against GitHub stable releases

The tray build SHALL check the latest stable GitHub Release once shortly after startup and every hour afterwards while automatic checking is enabled. Draft and prerelease releases SHALL be treated as no release. A 404 response SHALL mean the current version is up to date. A network error SHALL keep the last successful result and record the error. A build whose version is `dev` SHALL report the `disabled` state and SHALL NOT check.

#### Scenario: Newer release found

- **WHEN** the current version is 0.16.0 and the latest stable release is v0.16.1
- **THEN** the update state is `available` with latest version 0.16.1 and the release notes

#### Scenario: Prerelease ignored

- **WHEN** the latest release endpoint returns a prerelease v0.17.0-rc1
- **THEN** the update state is `idle` and no newer version is reported

#### Scenario: Network error keeps last result

- **WHEN** a previous check found 0.16.1 and the next check fails with a network error
- **THEN** latest version stays 0.16.1 and the error code is `network`

#### Scenario: Hourly check

- **WHEN** automatic checking is enabled and the startup check has run
- **THEN** the next scheduled check runs one hour later

#### Scenario: Automatic check disabled

- **WHEN** automatic checking is turned off
- **THEN** no scheduled check runs, and a manual check still runs

##### Example: version comparison

| Current | Latest release | Skipped | State |
| ------- | -------------- | ------- | ----- |
| 0.16.0 | v0.16.1 | (empty) | available |
| 0.16.0 | v0.16.0 | (empty) | idle |
| 0.16.0 | v0.16.1 | 0.16.1 | idle |
| 0.16.0 | v0.16.2 | 0.16.1 | available |
| dev | v0.16.1 | (empty) | disabled |
