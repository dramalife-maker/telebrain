# control-panel-usability Specification

## Purpose

Provide a usable shared control panel for the desktop shell and a local browser without duplicating frontend or backend state.

## Requirements

### Requirement: Accessible responsive control panel

The shared page SHALL keep every top-level tool and every inner section reachable, retain first-run setup, provide labelled controls and selected navigation state, and keep settings actions and fields usable in narrow windows. Empty lists SHALL explain their state. Tables SHALL scroll within their content region.

#### Scenario: Narrow settings window

- **WHEN** the operator opens settings at a viewport width of 390 CSS pixels
- **THEN** navigation, the status region, the brain indicator, Save, Apply and visible settings inputs remain reachable without clipping

#### Scenario: Empty catalog

- **WHEN** a project, memory, session or schedule list has no records
- **THEN** the page explains that no records exist and provides relevant next-step guidance


<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Observable settings state

The page SHALL distinguish unsaved edits, saved changes pending application, operations in progress and failures. Apply with unsaved edits SHALL save before applying. A failed save SHALL prevent application. Controls SHALL prevent concurrent save/apply requests. Switching tools SHALL retain unsaved edits and closing or refreshing SHALL warn about those edits.

#### Scenario: Save and apply edits

- **GIVEN** settings contain unsaved edits
- **WHEN** the operator applies changes
- **THEN** configuration is saved before the application request is sent
- **AND** successful application offers a reconnect link without claiming subsystem health

#### Scenario: Save failure

- **GIVEN** configuration save returns a validation error or fails over the network
- **WHEN** the operator attempts Save or Apply
- **THEN** edits remain, an error is visible and Apply is not sent
- **AND** the controls become usable again

#### Scenario: Edit during an outstanding save

- **GIVEN** a save is in progress
- **WHEN** the operator changes another field before the save completes
- **THEN** only the submitted snapshot becomes the saved baseline
- **AND** the newer edit remains marked unsaved

---
### Requirement: Keyboard accessible schedule drawer

The schedule drawer SHALL receive focus on opening, keep Tab navigation within the open drawer and restore focus on closing while preserving its existing dirty-change confirmation.

#### Scenario: Keyboard opens and closes drawer

- **WHEN** the operator opens a schedule and closes it with Escape
- **THEN** focus returns to its opening control

---
### Requirement: Shell stays inert behind the schedule drawer

While the schedule drawer is open, the navigation, top bar and status region SHALL be inert in the same way as the tool panels, and SHALL be restored when the drawer closes.

#### Scenario: Drawer traps focus away from the shell

- **GIVEN** the schedule drawer is open
- **WHEN** the operator presses Tab repeatedly
- **THEN** focus does not reach the navigation, top bar or status region

<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->