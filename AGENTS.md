## Learned User Preferences

- Prefer Spectra SDD workflow (`discuss` → `propose` → `apply` ⇄ `ingest` → `archive`) for non-trivial telebrain changes; confirm scope before implement.
- When `/spectra-apply` hits a parked change, unpark and continue automatically without asking.
- Keep code/test comments stating what and constraints only — no design rationale, old-vs-new narration, or “why this change is good”.
- In `config.example.yaml` (and similar config templates), comments stay one-liners that say what the field is; defaults, exception matrices, how-tos, and runtime behavior belong in README/openspec, not YAML comments.
- Prefer trailing Chinese purpose comments on `database/models` struct fields.
- Prefer Fiber console `Group` route registrations wrapped in `{ }` blocks (same style as settings).
- Do not commit `.cursor/hooks/state/` (continual-learning and similar local hook state); that path is gitignored.
- Prefer reusing Claude Code user-scope MCP credentials over duplicating the same secrets in project `config.yaml` when telebrain can resolve them.
- For Cursor ACP support: enable Cursor as a worker first; keep brain on Claude Code until auth and session MCP injection are proven.

## Learned Workspace Facts

- telebrain is a single-user Telegram agent gateway: a long-lived brain session plus per-run worker agents over ACP (`claude-agent-acp` today).
- The brain session uses an empty working directory and only the MCP tools telebrain explicitly injects and allowlists; it does not automatically inherit Cursor IDE user-scope MCP.
- notion-reporter credentials resolve from Claude Code user MCP in `~/.claude.json` (`mcpServers.notion-reporter`), with optional project `config.yaml` override; missing credentials means Notion routing stays disabled.
- When Notion routing is enabled, work/client todos go to notion-reporter `create_task`; personal reminders stay on local `mytodo_add`; ambiguous asks should clarify before writing.
- Cursor CLI ACP (`agent acp`) needs an agent profile for protocol quirks (auth, mode ids, resume, blocking extensions); first shipped scope is worker-only, not brain.
- `controllers/handler` unifies on `Request[TQuery,TBody]` aliases (`EmptyRequest` / `QueryRequest` / `BodyRequest`); path `:id` stays on `req.Ctx.Params`.
- Go side: every time is Taiwan time (`pkg/taipei`); there is no time zone setting. Times live in `time.Time`; database columns use `models.Time` (instant) and `models.When` (todo start/due: a date, or a date with a time) and are written with the `+08:00` offset; text without an offset is rejected, and migration `1795181515` rewrites older text to this form.
- Go side: the database is the repo-root `telebrain.db` (git-ignored copy of the Rust database); Go evolves its schema on this copy through `cmd/rdbms/migrate` and is independent of Rust. Tests use temporary databases only.
- Go side: the console front end is `views/` (index.html, css/, js/, embedded by `views/views.go`), a copy of `src/static/` that Go evolves on its own, served by `controllers/views` at `/`, `/settings` and `/static/*` behind the same-origin guard; its browser regression test is `scripts/test-views.cjs` (needs `PLAYWRIGHT_MODULE`).
- Go side: `sessions` keys on INTEGER `chat_id` and `thread_id` (NULL thread is the main chat, unique on `(chat_id, ifnull(thread_id, 0))`) and stores the provider session id as `agent_session_id`; `sessions.agent` references `agents(name)` with `ON DELETE SET NULL`, and a session whose agent is NULL opens a new session with the default brain agent. Saving settings updates `agents` in place and deletes only removed agents. The API keeps string ids and the key `acp_session_id`.
- Go side: agents are resolved through `services/agent/registry.go`, one entry per supported profile (claude-code, cursor, agy over ACP and codex over `codex exec --json`; kiro is not registered and resolves to an unsupported-profile error). ACP profiles live one per file in `services/agent/acp/` and implement `Profile` (spawn arguments, authenticate, mode, resume, model and effort) over a small `RPC` interface; the backend never branches on the profile name. Default commands and arguments come only from `domain/settings.ProfileDefaults` (agy runs `agy acp`). Agent processes start in their own process group and are ended as a tree (`taskkill /F /T` on Windows).
- Go side: codex runs headless in `services/agent/codex/`, one `codex exec --json` process per prompt (`exec resume <thread id>` to continue), always with approvals and sandbox bypassed, so the permission gate does not apply and a codex agent cannot be restricted tool by tool. The session id is empty until the first turn reports its thread id and the brain writes the session record again once it is known. The telebrain MCP server is injected per run with `-c mcp_servers.*` and its token only in the child environment. Very long prompts can exceed the Windows command line limit (not handled).
