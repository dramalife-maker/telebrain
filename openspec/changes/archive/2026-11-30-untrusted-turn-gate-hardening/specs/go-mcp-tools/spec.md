## ADDED Requirements

### Requirement: send_file resolves the final path before the project check

`send_file` SHALL resolve the requested path to its final target, following symbolic links, junctions and other reparse points, before checking that it lies inside a registered project, and SHALL refuse a path whose final target lies outside every registered project.

#### Scenario: Junction pointing outside the project

- **GIVEN** a junction inside a registered project that points to a folder outside every project
- **WHEN** `send_file` is asked to send a file through that junction
- **THEN** the request is refused
