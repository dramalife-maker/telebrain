# go-mcp-tools Specification

## Purpose

Requires the Go reimplementation's datetime, project and send_file MCP tools to behave like the Rust implementation, as verified by the tenth contract test batch, and tightens how permission requests are classified.

## Requirements

### Requirement: Datetime, project and send_file tool parity

The Go implementation SHALL provide `datetime_now`, `datetime_convert`, `datetime_add`, `project_list`, `project_propose` and `send_file` with the same arguments, responses, error texts and builtin whitelist registration as the Rust implementation, and `send_file` SHALL only send files inside registered projects.

#### Scenario: Tool contract tests

- **WHEN** `Test_DatetimeTools_NowConvertAdd`, `Test_ProjectTools_ListAndPropose`, `Test_SendFile_OutsideProject_Rejected` and `Test_SendFile_InsideProject_Delivered` run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-mcp-tools
updated: 2026-11-23
code:
  - contract-tests/harness/instance.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
tests:
  - contract-tests/kiro_brain_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
-->

---
### Requirement: Permission requests with unknown path fields are unsafe

When classifying an agent permission request, a request whose raw input contains a path-like field other than `file_path`, `path` or `Path` SHALL be treated as unsafe and SHALL NOT be allowed by path-based read rules.

#### Scenario: Read tool using another path field

- **GIVEN** a read-kind permission request whose input carries the path in a field named `target`
- **WHEN** the request is classified
- **THEN** it is treated as unsafe and denied by the read-only gate


<!-- @trace
source: go-mcp-tools
updated: 2026-11-23
code:
  - contract-tests/harness/instance.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
tests:
  - contract-tests/kiro_brain_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
-->

---
### Requirement: Advice read gate checks the kind before the title

The advice discussion read gate SHALL allow a request by its tool title only when the request kind is other and it carries neither a command nor paths.

#### Scenario: Whitelisted title with a command

- **GIVEN** a request whose title is on the allowed list but which carries a command
- **WHEN** the advice read gate evaluates it
- **THEN** it is not allowed by title

<!-- @trace
source: go-mcp-tools
updated: 2026-11-23
code:
  - contract-tests/harness/instance.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
tests:
  - contract-tests/kiro_brain_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
-->

---
### Requirement: send_file resolves the final path before the project check

`send_file` SHALL resolve the requested path to its final target, following symbolic links, junctions and other reparse points, before checking that it lies inside a registered project, and SHALL refuse a path whose final target lies outside every registered project.

#### Scenario: Junction pointing outside the project

- **GIVEN** a junction inside a registered project that points to a folder outside every project
- **WHEN** `send_file` is asked to send a file through that junction
- **THEN** the request is refused

<!-- @trace
source: untrusted-turn-gate-hardening
updated: 2026-11-30
code:
  - AGENTS.md
  - CHANGELOG.md
  - domain/agent/agent.go
  - domain/inbox/advice_discussion.go
  - domain/project/project.go
  - domain/project/realpath.go
  - services/agent/acp/backend.go
  - services/agent/acp/profile.go
  - services/agent/acp/rpc.go
  - services/agent/isolated.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/mcp/general_tools.go
tests:
  - domain/inbox/advice_discussion_test.go
  - domain/project/realpath_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/secret_internal_test.go
  - services/inbox/advice_test.go
  - services/inbox/classifier_test.go
  - services/mcp/general_tools_test.go
-->

---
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

<!-- @trace
source: project-list-path
updated: 2026-12-08
code:
  - AGENTS.md
  - CHANGELOG.md
  - scripts/test-views.cjs
  - services/mcp/general_tools.go
  - services/mcp/server.go
  - views/index.html
tests:
  - contract-tests/project_tools_test.go
  - services/mcp/general_tools_test.go
-->