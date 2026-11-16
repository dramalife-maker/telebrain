## ADDED Requirements

### Requirement: Inbox entry on Overview

The Overview side column SHALL show, above the active agent work, an inbox section titled `收件匣` with the line `<n> 個待確認 · <m> 則建議` counting only items that are not expired, and a link `<pending_count> →` that opens the Inbox tool. When `pending_count` is 0 the line SHALL read `都處理完了` and the link SHALL still open the Inbox tool. When the inbox is not enabled the section SHALL be hidden. When reading the inbox fails the section SHALL show `無法載入收件匣` without affecting the rest of the Overview. The section SHALL use the same `GET /api/inbox` result as the navigation badge and SHALL NOT send its own request.

#### Scenario: Pending items

- **GIVEN** `GET /api/inbox` returns 3 pending candidates, 1 pending advice and 1 expired candidate with `pending_count` 4
- **WHEN** the Overview tool is shown
- **THEN** the section reads `3 個待確認 · 1 則建議` with the link `4 →`

#### Scenario: Open the inbox

- **WHEN** the operator selects the link
- **THEN** the Inbox tool is active

#### Scenario: Inbox disabled

- **GIVEN** `GET /api/inbox` returns `enabled: false`
- **WHEN** the Overview tool is shown
- **THEN** no inbox section is visible

