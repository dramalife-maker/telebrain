## ADDED Requirements

### Requirement: ACP agents start without Git Bash shell variables on Windows

On Windows, the process wrapper that launches every ACP agent CLI SHALL remove `MSYSTEM`, `EXEPATH` and `SHELL` from the environment of the agent process it starts, and SHALL pass every other environment variable unchanged. On non-Windows platforms the agent environment SHALL be unchanged.

#### Scenario: Started from a Git Bash derived shell

- **GIVEN** telebrain runs with `MSYSTEM=MINGW64`, `EXEPATH=C:\Program Files\Git\bin` and `SHELL=C:\Program Files\Git\bin\bash.exe` in its environment
- **WHEN** an ACP agent is started
- **THEN** the agent process environment contains none of `MSYSTEM`, `EXEPATH` and `SHELL`

#### Scenario: Other variables are kept

- **GIVEN** telebrain runs with `TELEBRAIN_LOG_DIR` set
- **WHEN** an ACP agent is started
- **THEN** the agent process environment contains `TELEBRAIN_LOG_DIR` with the same value
