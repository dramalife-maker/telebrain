## ADDED Requirements

### Requirement: Command replies are captured without background-turn interference

Test helpers that capture the reply to a slash command SHALL take the first `sendMessage` to the same chat and thread sent after the command, and SHALL NOT treat an `editMessageText` from an earlier background turn as the reply. The affected tests SHALL keep passing against both the Rust and Go executables.

#### Scenario: Earlier background edit arrives after the snapshot

- **GIVEN** a previous `/task` background turn whose final placeholder edit is delayed until after the next command's snapshot
- **WHEN** the next command's reply is captured
- **THEN** the helper returns that command's own reply, not the earlier edit

#### Scenario: Deterministic ordering test

- **GIVEN** the fake Bot API delays the previous background turn's final edit until after the next command's snapshot
- **WHEN** `Test_Task_ExtractionFallback`'s reply capture runs against the Rust and Go executables
- **THEN** it passes on every run, and the same setup fails with the previous helper
