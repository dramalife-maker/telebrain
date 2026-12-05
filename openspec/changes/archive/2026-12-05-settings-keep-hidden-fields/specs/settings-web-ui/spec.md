## ADDED Requirements

### Requirement: Saving keeps settings without a field

When the settings page saves, the submitted configuration SHALL start from the complete configuration last loaded from or saved to the server and SHALL overlay only the values of the fields shown on the page, so that a setting without a field on the page is sent back with its stored value.

#### Scenario: Hidden setting keeps its value

- **GIVEN** the loaded configuration has `brain.doc_download_retention_hours` 72, which has no field on the page
- **WHEN** the operator turns off `在頂端顯示收件匣頁籤` and chooses `儲存`
- **THEN** the save request carries `brain.doc_download_retention_hours` 72 and the settings are not pending apply

