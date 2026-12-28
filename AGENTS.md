# AGENTS.md

Project-wide rules for agents working in this repo. What each subsystem does now lives in `docs/subsystems/`: before changing an area, read its file from the table below.

## Preferences

- Prefer Spectra SDD workflow (`discuss` → `propose` → `apply` ⇄ `ingest` → `archive`) for non-trivial telebrain changes; confirm scope before implement.
- When `/spectra-apply` hits a parked change, unpark and continue automatically without asking.
- Keep code/test comments stating what and constraints only — no design rationale, old-vs-new narration, or “why this change is good”.
- In `config.example.yaml` (and similar config templates), comments stay one-liners that say what the field is; defaults, exception matrices, how-tos, and runtime behavior belong in README/openspec, not YAML comments.
- Prefer trailing Chinese purpose comments on `database/models` struct fields.
- Prefer Fiber console `Group` route registrations wrapped in `{ }` blocks (same style as settings).
- Prefer reusing Claude Code user-scope MCP credentials over duplicating the same secrets in project `config.yaml` when telebrain can resolve them.
- For Cursor ACP support: enable Cursor as a worker first; keep brain on Claude Code until auth and session MCP injection are proven.
- `CHANGELOG.md` entries are read by the owner in the console's 更新紀錄 dialog: one short sentence per entry in 繁體中文, saying what the user can now do or what changed for them (e.g. 「外部同步改為實驗功能，預設關閉，可在設定 → 實驗功能打開」). No API paths, field names, function names, test names or implementation details; those belong in the commit message. Existing entries are not rewritten. `changelog_entries_test.go` checks entries under `[Unreleased]` and releases after 0.42.0 for backticks, API or code paths, snake_case or CamelCase names, and function or test names; all-caps environment variable names such as `CODEX_HOME` are allowed.

## Project

- telebrain is a single-user Telegram agent gateway: a long-lived brain session plus per-run worker agents over ACP (`claude-agent-acp` today).
- Build and checks: `make build`, `make test`, `make linter`, `make wire`; before pushing also `make linter-new` (errcheck and nilerr on code added since the merge base with `origin/main`). `make test-race` needs cgo and does not run on this Windows machine; the CI race job is the reference: it runs only after a push to `main`, split into shards that run at the same time (`RACE_SHARD`, `RACE_SHARDS` in the Makefile), and a release needs every shard of the latest `main` race run to have passed. Builds use `go.work`; set `GOWORK=off` only to run `contract-tests/`.
- `make test` and `make linter` pass on Linux and Windows; GitHub Actions (`.github/workflows/test.yml`) runs both on each, tests in random order (`-shuffle=on`), with the race detector on Linux after pushes to `main` only, plus `make linter-new`. `make linter` includes gofmt and forbids `time.Sleep` outside `_test.go` files. A `ui` job runs `npm run test-views` and `npm run test-mini` (Playwright pinned in `package.json`) on Linux, on every push to `main` and on PRs that touch `views/`, the UI test scripts, `package*.json` or the workflow, and uploads the screenshots as the `ui-screenshots` artifact. A test that needs Windows (cmd.exe, `.cmd` launchers, backslash paths, junctions) goes in a `_windows_test.go` file or branches on `runtime.GOOS`.
- `telebrain.db` is real data: never read its contents. Tests always use a temporary database; one that needs the schema gets it from `cmd/rdbms/migrate/migratetest`, not `migrate.Run`.
- Folder layout and layering rules: `docs/design/go-structure.md`. System architecture: `docs/design/architecture.md`. Console front end: `docs/design/frontend.md`. Before writing or changing the console or Mini App front end, read the table of shared components at its top: use what is there instead of writing another copy, and update the table when you add a shared function.
- Behaviour is specified in `openspec/specs/` and `contract-tests/`.
- `openspec_tasks_test.go` checks every `tasks.md`: a ticked task's `[after: …]` tasks are ticked too, and a change archived from 2026-12-24 on has every task ticked (finish or remove a task before archiving).
- Before fixing a bug or opening a change for an existing problem, check `.claude/docs/problems/index.md` and read any matching record first.

## Subsystems

| File | Covers |
| --- | --- |
| [foundation.md](docs/subsystems/foundation.md) | 基礎：資料庫、設定、時間、id、AI 用量紀錄 |
| [brain.md](docs/subsystems/brain.md) | 大腦 session、指令與權限 |
| [agents.md](docs/subsystems/agents.md) | Agent、AI Provider、專案與短期 agent |
| [console.md](docs/subsystems/console.md) | 控制台、設定與首次設定 |
| [desktop.md](docs/subsystems/desktop.md) | 系統匣、Windows 資源與自我更新 |
| [telegram.md](docs/subsystems/telegram.md) | Telegram：訊息、主題、Mini App 與使用者帳號 |
| [mcp.md](docs/subsystems/mcp.md) | MCP 工具、長期記憶與外部閘道 |
| [todos.md](docs/subsystems/todos.md) | 待辦與外部同步 |
| [schedules.md](docs/subsystems/schedules.md) | 排程、followup 與排程草稿 |
| [inbox.md](docs/subsystems/inbox.md) | 收件匣擷取、候選與 digest |
| [inbox-advice.md](docs/subsystems/inbox-advice.md) | 收件匣主動建議、討論與習慣學習 |
| [coworker.md](docs/subsystems/coworker.md) | 同事群組（實驗功能） |
| [heartbeat.md](docs/subsystems/heartbeat.md) | 心跳與每日簡報 |
| [studios.md](docs/subsystems/studios.md) | 工作室：窗口與 worker、回報、停止與上限、控制台分頁 |

## Keeping these docs

- A new or changed fact about a subsystem goes into that subsystem's file under `docs/subsystems/`, one bullet per topic, stating what it is and its constraints. A new subsystem gets a new file and a row in the table above.
- This file holds only project-wide rules and preferences. Keep it under 8 KB.
