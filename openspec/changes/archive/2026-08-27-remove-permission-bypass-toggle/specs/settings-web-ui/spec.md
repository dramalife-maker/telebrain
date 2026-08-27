## ADDED Requirements

### Requirement: Settings page has no permission-bypass control

The settings page SHALL NOT render any control for a permission-bypass default, and the config JSON exchanged with `/settings/api/config` SHALL NOT include a `permissions` field.

#### Scenario: Settings page has no bypass checkbox

- **WHEN** the operator opens `/settings`
- **THEN** the rendered page contains no checkbox or field labeled for permission bypass

#### Scenario: Config JSON omits permissions

- **WHEN** the settings page requests or saves the current config via `/settings/api/config`
- **THEN** the JSON body has no `permissions` key
