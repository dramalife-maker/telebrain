## MODIFIED Requirements

### Requirement: Shared front-end logic

Pure front-end logic used by both the desktop console and the Mini App (Taiwan timezone and date formatting, month week calculation, the todo store, icons, draft diffing, memo validation, element creation, and the inbox advice grouping, proposal comparison, tracking input check, send destination text and discussion commands) SHALL live in `views/js/shared/`, loaded first by both; moving it SHALL NOT change desktop behavior. Shared files SHALL NOT read desktop page state.

#### Scenario: Desktop behavior is unchanged after moving shared logic

- **WHEN** the shared logic is moved and the desktop view tests run
- **THEN** every existing desktop scenario passes
