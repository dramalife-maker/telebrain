## ADDED Requirements

### Requirement: Dialog close controls are icons

The close control at the top right of the connector dialog and of the changelog dialog SHALL show a close icon (an X drawn with inline SVG or CSS, not the text `關閉`), SHALL keep `aria-label="關閉"`, SHALL be at least 32 by 32 CSS pixels, and SHALL show a visible focus ring. Both dialogs SHALL use the same close icon style. Each control SHALL behave as before, including the connector dialog asking before discarding unsaved changes.

#### Scenario: Close icon

- **WHEN** the operator opens the connector dialog or the changelog dialog
- **THEN** its top-right close control shows an icon with no visible text
- **AND** its accessible name is `關閉`
