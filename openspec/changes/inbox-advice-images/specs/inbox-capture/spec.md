## MODIFIED Requirements

### Requirement: Media without downloadable understanding stores metadata only

When an eligible message has media and no usable text body beyond an optional caption, the system SHALL still append a JSONL line that records media kind and available metadata such as file name. Capture itself SHALL NOT download media bodies; proactive advice MAY download the photos of the records it analyses as defined by `inbox-advice-images`.

#### Scenario: Photo without caption stores metadata

- **WHEN** an eligible inbound photo message has no caption
- **THEN** a JSONL line is appended describing media kind `photo` (or equivalent)
- **THEN** the line does not require a downloaded file path for analysis

#### Scenario: Caption is stored as text when present

- **WHEN** an eligible inbound media message includes a caption
- **THEN** the JSONL line includes that caption as text in addition to media metadata
