## MODIFIED Requirements

### Requirement: Accessible responsive control panel

The shared page SHALL keep every top-level tool and every inner section reachable, retain first-run setup, provide labelled controls and selected navigation state, and keep settings actions and fields usable in narrow windows. Empty lists SHALL explain their state. Tables SHALL scroll within their content region.

#### Scenario: Narrow settings window

- **WHEN** the operator opens settings at a viewport width of 390 CSS pixels
- **THEN** navigation, the status region, the brain indicator, Save, Apply and visible settings inputs remain reachable without clipping

#### Scenario: Empty catalog

- **WHEN** a project, memory, session or schedule list has no records
- **THEN** the page explains that no records exist and provides relevant next-step guidance

## ADDED Requirements

### Requirement: Shell stays inert behind the schedule drawer

While the schedule drawer is open, the navigation, top bar and status region SHALL be inert in the same way as the tool panels, and SHALL be restored when the drawer closes.

#### Scenario: Drawer traps focus away from the shell

- **GIVEN** the schedule drawer is open
- **WHEN** the operator presses Tab repeatedly
- **THEN** focus does not reach the navigation, top bar or status region
