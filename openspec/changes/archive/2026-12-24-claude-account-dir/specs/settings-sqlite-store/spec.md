## ADDED Requirements

### Requirement: Claude Providers name their account folder

A provider of kind `claude-code` SHALL have an account folder `config_dir`, stored in `providers.config_dir`; providers of other kinds SHALL have none, and a save that gives one SHALL be refused naming the provider. An empty `config_dir` SHALL mean the default Claude login of the machine and SHALL launch exactly as before. A non-empty `config_dir` SHALL be trimmed, MAY start with `~` for the home folder, and after that expansion and cleaning SHALL be an absolute path on a local drive (on Windows a drive letter followed by a colon; a UNC or device path such as `\\server\share`, `//server/share` or `\\?\…` SHALL be refused); otherwise the save SHALL be refused naming the provider. A stored value that does not pass this check SHALL NOT be used: the provider SHALL NOT start and no file in it SHALL be read. Two providers SHALL NOT share a non-empty `config_dir` after expansion and cleaning, compared without regard to case on Windows; this is checked by the application, and the database SHALL only check that a non-empty `config_dir` belongs to a `claude-code` provider. Launching an agent of such a provider SHALL add `CLAUDE_CONFIG_DIR=<expanded config_dir>` to its process environment, after the provider's environment variables. A provider environment variable named `CLAUDE_CONFIG_DIR`, compared without regard to case, SHALL be refused on save naming the provider. The settings API SHALL return `config_dir` as stored, unmasked. Existing providers SHALL get an empty `config_dir` and launch unchanged.

#### Scenario: Work account launches with its folder

- **GIVEN** provider `Claude（工作）` of kind `claude-code` with `config_dir` `C:\Users\me\.claude-work`
- **WHEN** an agent of that provider starts
- **THEN** its process environment has `CLAUDE_CONFIG_DIR=C:\Users\me\.claude-work`

#### Scenario: Empty folder keeps the default login

- **GIVEN** provider `Claude Code` with an empty `config_dir`
- **WHEN** an agent of that provider starts
- **THEN** its process environment has no `CLAUDE_CONFIG_DIR` added by telebrain

#### Scenario: Folder in the environment variables is refused

- **WHEN** settings are saved with provider `Claude（工作）` holding an environment variable `claude_config_dir`
- **THEN** the save is refused naming `Claude（工作）` and nothing is stored

#### Scenario: Network folder is refused

- **WHEN** settings are saved with `config_dir` `//server/share`
- **THEN** the save is refused naming the provider and no network path is opened

#### Scenario: Relative folder is refused

- **WHEN** settings are saved with `config_dir` `claude-work`
- **THEN** the save is refused naming the provider

### Requirement: A Claude Provider without a login does not start

When an agent of a `claude-code` provider with a non-empty `config_dir` is to start, and that folder holds no `.credentials.json` and the provider's environment variables hold neither `ANTHROPIC_API_KEY` nor `ANTHROPIC_AUTH_TOKEN`, the start SHALL fail with an error that names the provider and says its account folder is not logged in, and SHALL NOT fall back to another folder or the default login. A provider with an empty `config_dir` SHALL NOT be checked this way.

#### Scenario: Folder not logged in

- **GIVEN** provider `Claude（工作）` with `config_dir` `C:\Users\me\.claude-work` that has no `.credentials.json`
- **WHEN** a schedule of an agent of that provider runs
- **THEN** the run fails with an error naming `Claude（工作）` and saying it is not logged in
- **AND** no agent process starts

### Requirement: Changing an account folder starts its conversations again

When a save changes the `config_dir` of a provider, every live brain session of the main conversation or a topic whose agent uses that provider SHALL end, the main conversation first asking it for a continuation summary as `/agent` does, and the next turn SHALL open a new session with the new folder. A studio whose PM uses that provider SHALL have its PM renewed from its notes before its next turn. Running workers, sub-workers and scheduled runs SHALL NOT be stopped; the agents they start after the save SHALL use the new folder.

#### Scenario: Main conversation continues from a summary

- **GIVEN** the brain agent uses provider `Claude（工作）` and the main conversation has a live session
- **WHEN** the owner changes the provider's `config_dir` and saves
- **THEN** the session ends after a summary, and the next message opens a session with the new folder that receives the summary
