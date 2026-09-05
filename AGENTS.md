## Learned User Preferences

- Prefer Spectra SDD workflow (`discuss` → `propose` → `apply` ⇄ `ingest` → `archive`) for non-trivial telebrain changes; confirm scope before implement.
- When `/spectra-apply` hits a parked change, unpark and continue automatically without asking.
- Keep code/test comments stating what and constraints only — no design rationale, old-vs-new narration, or “why this change is good”.
- In `config.example.yaml` (and similar config templates), comments stay one-liners that say what the field is; defaults, exception matrices, how-tos, and runtime behavior belong in README/openspec, not YAML comments.
- Do not commit `.cursor/hooks/state/` (continual-learning and similar local hook state); that path is gitignored.
- Prefer reusing Claude Code user-scope MCP credentials over duplicating the same secrets in project `config.yaml` when telebrain can resolve them.
- For Cursor ACP support: enable Cursor as a worker first; keep brain on Claude Code until auth and session MCP injection are proven.

## Learned Workspace Facts

- telebrain is a single-user Telegram agent gateway: a long-lived brain session plus per-run worker agents over ACP (`claude-agent-acp` today).
- The brain session uses an empty working directory and only the MCP tools telebrain explicitly injects and allowlists; it does not automatically inherit Cursor IDE user-scope MCP.
- notion-reporter credentials resolve from Claude Code user MCP in `~/.claude.json` (`mcpServers.notion-reporter`), with optional project `config.yaml` override; missing credentials means Notion routing stays disabled.
- When Notion routing is enabled, work/client todos go to notion-reporter `create_task`; personal reminders stay on local `mytodo_add`; ambiguous asks should clarify before writing.
- Cursor CLI ACP (`agent acp`) needs an agent profile for protocol quirks (auth, mode ids, resume, blocking extensions); first shipped scope is worker-only, not brain.
