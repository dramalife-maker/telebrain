## ADDED Requirements

### Requirement: Allowed chat topic list validation

The topic list field of an allowed chat row SHALL accept comma-separated integers and the literal `null`. Only the literal `null`, matched case-sensitively, SHALL produce a `null` entry in `thread_ids`. Empty segments SHALL be ignored. A blank field SHALL omit `thread_ids`. Any other segment, or a non-blank field that contains no segments after empty ones are ignored, SHALL be invalid. When any row is invalid, saving SHALL NOT send `PUT /settings/api/config`, applying SHALL NOT send the apply request, the Chat section SHALL become visible, the invalid field SHALL show an error below its row and receive focus, and the entered text SHALL remain.

#### Scenario: Invalid topic text blocks saving

- **GIVEN** an allowed chat row has the topic list `12a, 34`
- **WHEN** the operator selects Save
- **THEN** no `PUT /settings/api/config` request is sent
- **AND** the field shows an error and keeps `12a, 34`

#### Scenario: Invalid topic text blocks applying

- **GIVEN** an allowed chat row has the topic list `12a, 34`
- **WHEN** the operator selects Apply
- **THEN** neither `PUT /settings/api/config` nor the apply request is sent

#### Scenario: Trailing comma does not admit General

- **GIVEN** an allowed chat row has the topic list `34,`
- **WHEN** the operator saves settings
- **THEN** the submitted `thread_ids` is `[34]`

##### Example: topic list parsing

| Field | Submitted `thread_ids` |
| ----- | ---------------------- |
| blank | omitted |
| `null` | `[null]` |
| `null, 42` | `[null, 42]` |
| `34,` | `[34]` |
| `12a, 34` | blocked |
| `1.5` | blocked |
| `NULL` | blocked |
| `,` | blocked |
