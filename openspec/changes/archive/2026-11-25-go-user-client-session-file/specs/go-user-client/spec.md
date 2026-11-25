## ADDED Requirements

### Requirement: Session file is separate and tolerates unreadable content

The Go implementation SHALL store the user-client session in its own file `telegram_user.gotd.session` under the data directory, never in the file name used by the former Rust implementation. A session file that cannot be parsed SHALL be treated as no session: the status SHALL report that login is required, a login attempt SHALL proceed to request the code and SHALL overwrite the file with the new session, and the inbox SHALL stay inactive until a valid session exists. The process SHALL log one warning naming the file, without its content. When `telegram_user.gotd.session` does not exist and the old `telegram_user.session` parses as a gotd session, it SHALL be renamed to the new name once at startup; a file that does not parse SHALL be left untouched.

#### Scenario: Leftover file in another format

- **GIVEN** `telegram_user.gotd.session` contains bytes that are not a valid session
- **WHEN** the operator starts a login from the settings page
- **THEN** the code request succeeds and the completed login replaces the file with a valid session

#### Scenario: A Go session under the old name is moved once

- **GIVEN** `telegram_user.gotd.session` does not exist and `telegram_user.session` is a valid gotd session
- **WHEN** the user client starts
- **THEN** the file is renamed to `telegram_user.gotd.session` and used without a new login

#### Scenario: Rust session file is ignored

- **GIVEN** a `telegram_user.session` file left by the former Rust implementation and no `telegram_user.gotd.session`
- **WHEN** the status is requested
- **THEN** it reports that login is required and the old file is not modified
