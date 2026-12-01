## ADDED Requirements

### Requirement: Group re-evaluation identifies triggers unambiguously

The group re-evaluation prompt SHALL label each triggering record with the same key name the output schema asks for, and SHALL state which records are inbound and therefore must be assigned. When the output cannot be parsed, the log entry SHALL include the model output cleaned by the untrusted-field sanitizer and cut to at most 2000 characters, together with the member ids and trigger ids. Parsing SHALL continue to reject ids that are not triggering inbound records or not group members.

#### Scenario: Trigger labels match the schema

- **WHEN** the group re-evaluation input is built for inbound record `1278714` and outbound record `1278715`
- **THEN** each record line names its id with the key used in the output schema and marks its direction
- **AND** the instructions say only inbound ids are assigned

#### Scenario: Unparseable output is logged

- **WHEN** the model output fails to parse
- **THEN** the failure log contains the sanitized output of at most 2000 characters, the member ids and the trigger ids
