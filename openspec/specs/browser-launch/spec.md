# browser-launch Specification

## Purpose

Expose the existing local control panel in the default browser while retaining the native desktop window and a single application runtime.

## Requirements

### Requirement: Open shared control panel in browser

The Windows tray menu SHALL provide both the existing native-window entry and a browser entry. The browser entry SHALL open the latest shared settings URL using the system browser without starting another application runtime. Missing URLs and browser-launch failures SHALL produce a visible message. The UI listener SHALL remain loopback-only.

#### Scenario: Running mode browser entry

- **WHEN** the operator selects the browser entry after the runtime reports its URL
- **THEN** the default browser opens that reported URL
- **AND** the native-window entry remains available

#### Scenario: Setup mode browser entry

- **GIVEN** setup mode uses an OS-assigned port
- **WHEN** the operator selects the browser entry
- **THEN** the browser opens that actual setup URL rather than a hard-coded port

#### Scenario: URL not ready or browser unavailable

- **WHEN** the browser entry is selected without a reported URL or the system browser fails to launch
- **THEN** the application reports the problem and keeps running
