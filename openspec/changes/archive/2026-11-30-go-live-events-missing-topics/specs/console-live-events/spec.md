## ADDED Requirements

### Requirement: Every console topic has a publisher

Every topic the console subscribes to SHALL be emitted by production code: `inbox`, `advice-thread` and `settings` SHALL be emitted after the writes listed in "Change detection for every writer", whichever component wrote them, and `status`, `brain` and `logs` SHALL be emitted by the once-per-second check while at least one stream is open.

#### Scenario: Brain reply in an advice discussion

- **GIVEN** the console has an open event stream and shows the discussion of advice `#12`
- **WHEN** the brain answer to a discussion message of `#12` is recorded
- **THEN** the stream receives an `advice-thread` event and the panel shows the answer without switching advice

#### Scenario: New advice reaches the inbox list

- **GIVEN** the console has an open event stream
- **WHEN** a new advice batch is saved
- **THEN** the stream receives an `inbox` event

#### Scenario: Settings saved

- **WHEN** the settings are saved
- **THEN** the stream receives a `settings` event

#### Scenario: Log grows

- **GIVEN** a stream is open
- **WHEN** a line is appended to the newest log file
- **THEN** the stream receives a `logs` event within about one second
