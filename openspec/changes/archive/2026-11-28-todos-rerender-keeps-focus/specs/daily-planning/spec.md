## ADDED Requirements

### Requirement: Todo list re-render keeps keyboard focus

When the todo list re-renders while an element inside a todo row has focus, and that todo and element still exist after the re-render, focus SHALL return to the same element of the same todo. When the todo no longer exists, focus SHALL move to the list container rather than to the page body.

#### Scenario: Type change response re-renders the list

- **GIVEN** the operator changed a todo's type and moved focus to that todo's title before the update response arrived
- **WHEN** the response re-renders the list
- **THEN** the title of that todo still has focus and Shift+F10 opens its context menu

#### Scenario: Focused todo disappears

- **GIVEN** a todo row element has focus
- **WHEN** a re-render removes that todo
- **THEN** focus moves to the todo list container
