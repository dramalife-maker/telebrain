## ADDED Requirements

### Requirement: project_list shows each project's path

`project_list` SHALL answer a JSON object `{"projects":[...]}` whose entries are the enabled projects, each with `name`, `path` (the same resolved absolute path `send_file` checks against), `writable` (boolean) and `description` (empty string when none). With no enabled project it SHALL answer `{"projects":[],"hint":"還沒有註冊任何專案。可以用 project_propose 提議一個。"}`. Its tool description SHALL name the fields and say the returned path can be used to build the `path` of `send_file`.

#### Scenario: Projects are listed with their paths

- **GIVEN** an enabled writable project `notes` at `D:\work\notes` with description `筆記`, and an enabled read-only project `docs` at `D:\work\docs` without description
- **WHEN** `project_list` is called
- **THEN** it answers JSON whose `projects` are `{"name":"notes","path":"D:\\work\\notes","writable":true,"description":"筆記"}` and `{"name":"docs","path":"D:\\work\\docs","writable":false,"description":""}`

#### Scenario: No project

- **GIVEN** no enabled project
- **WHEN** `project_list` is called
- **THEN** it answers `{"projects":[],"hint":"還沒有註冊任何專案。可以用 project_propose 提議一個。"}`