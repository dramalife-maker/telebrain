## MODIFIED Requirements

### Requirement: Inbox step reachable from settings

The settings page's inbox section SHALL offer `連接帳號` or `重新登入` that opens the shared inbox connection in a dialog instead of the wizard page. When the user account is not connected and no API credentials are stored, the dialog SHALL start at the API key instructions. When API credentials are stored, the dialog SHALL skip the credential step and ask for the phone number and code.

#### Scenario: Reopen after skipping

- **GIVEN** the operator skipped the inbox step during setup
- **WHEN** the operator chooses `連接帳號` from the settings page
- **THEN** a dialog opens at the API key instructions and completing it saves the watched chats
