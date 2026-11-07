## MODIFIED Requirements

### Requirement: Overview is the default landing tool

The control panel SHALL open the Overview tool when the root path is requested without a `view` query. The Overview tool SHALL show the reason when the mode from `GET /api/status` is `setup` and the reason is non-empty. When no saved settings exist and the resolved tool is Overview, the panel SHALL open the Settings tool in simple setup mode instead.

#### Scenario: Root path opens Overview

- **GIVEN** saved settings exist
- **WHEN** the operator opens `/`
- **THEN** the Overview tool is the active view

#### Scenario: First run opens simple setup

- **GIVEN** no saved settings exist
- **WHEN** the operator opens `/`
- **THEN** the Settings tool is active in simple setup mode

#### Scenario: Settings path keeps opening Settings

- **WHEN** the operator opens `/settings` without a `view` query
- **THEN** the Settings tool is the active view
