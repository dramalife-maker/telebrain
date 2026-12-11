## ADDED Requirements

### Requirement: Self-destructing photos are not downloaded

A photo whose message carries a self-destruct timer SHALL NOT be downloaded or stored, SHALL NOT be retried, and SHALL be listed in the analysis prompt as a self-destructing photo that was not loaded. Other photos SHALL keep the existing download behaviour.

#### Scenario: Timed photo is skipped

- **GIVEN** a batch with a photo whose message has a self-destruct timer of 10 seconds
- **WHEN** the batch is prepared for analysis
- **THEN** no file is stored for it, no retry is scheduled, and the prompt states that a self-destructing photo was not loaded