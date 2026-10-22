# Changelog

All notable changes to this project are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/en/1.0.0/); version numbers
match `Cargo.toml`.

## [Unreleased]

### Added

- 心跳：定時喚醒主對話的 agent，依 brain 工作目錄根目錄的 `HEARTBEAT.md` 清單行動；回覆 `HEARTBEAT_OK` 時不發訊息。設定頁「大腦」分頁可設定啟用、間隔（分鐘）與活動時段。
- 心跳清單 MCP 工具 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove`：在聊天裡增刪 `HEARTBEAT.md` 項目（只動 `- ` 項目、寫暫存檔再 rename）；預設 briefing 補上使用時機說明。

## [0.7.0] - 2026-10-07

### Added

- Inbox 確認後的待辦可送往可設定的 todo destination（`mcp_agent` 目的地）。

### Security

- `mcp_agent` 目的地改以 Auto 模式搭配權限閘，只放行目的地 MCP 的工具（以工具前綴比對）；被拒的請求會記錄 log（title 截斷並跳脫控制字元）。
- Inbox 文字以不可信標記包住後再交給 agent。

### Fixed

- 正常模式套用設定時，等舊的 MCP listener 釋放後才重綁同一個 port，不再誤報「port 已被其他程式佔用」而退回設定模式。
- 設定頁「檢查連接埠」一律以 `127.0.0.1` 判斷，與實際綁定和儲存驗證一致。

## [0.6.0] - 2026-10-05

### Added

- Telegram 文件上傳：文件存入 agent session cwd，並記錄下載、清除過期暫存檔。
- MTProto 超大文件 fallback；update stream 閒置停滯時自動重連 receive loop。
- `/agent` 切換前先產生摘要。
- 同一 session 內，非指令訊息改為並行派送。
- 桌面排程範本目錄與套用流程。
- ACP prompt 閒置逾時，並可重開已失效的 brain session。
- Session 模式由 Ask/Plan 改為 Auto/Bypass。
- Inbox：確認動作後顯示 toast/alert 與狀態按鈕；排程 digest 走完整 secretary pipeline。
- Settings：排程 agent model 下拉選單、桌面列表顯示 schedule id、user-client 登入後提醒套用。
- Brain briefing 加入「回覆保持簡潔」。

### Changed

- `format=markdown` 改以 richMessage 送出，不再用 MarkdownV2。
- Inbox update pump 與持久化分離（backpressure）；JSONL 依訊息身分去重。

### Fixed

- MCP 工具接受數字型 `chat_id` / `thread_id`。
- MCP followup / schedule 在僅有一個 active session 時回退使用其 thread。
- Inbox digest classifier 改用絕對 ACP cwd。

## [0.5.0] - 2026-09-07

### Added

- Deferred MCP followups (`followup_add` / `list` / `cancel` /
  `complete`): after a non-blocking handoff the brain can end the turn
  while a short-lived agent polls later; progress goes to Telegram, and
  completion silent-notifies the original brain session (including task
  topics). Followups are stored separately from `schedules`.
- Editable brain briefing stored in SQLite, with a Settings control to
  reload the built-in default template.
- Operator salutation for hello and briefing (`{{operator}}`), including
  a greeting emoji on hello.
- Telegram user-client login and long-lived inbox receive (MTProto), with
  API credentials persisted after login and inbox data under `.brain`
  (with legacy path migrate).
- Optional display labels on inbox / chat whitelist entries.
- Rich Markdown input for `richMessage` sends; richer foldable / text
  blocks; prefer Markdown and fall back when blocks are invalid.
- ACP session timeouts with Windows process-tree cleanup on expiry.
- Startup purge of daily log files older than 7 days.
- Agent login-expiry hints and ACP stderr logging when dispatch fails.

### Changed

- Inbox DM and group whitelist tables merged into one schema.
- Default brain briefing distinguishes `schedule_add` (timed reminders)
  from `followup_add` (post-handoff progress tracking) and tells the
  brain to end the turn instead of polling status in-loop.

### Fixed

- Apply-and-restart preflight no longer treats the self-held MCP port as
  a conflict.
- `send_message` again accepts `html` in the format allowlist.
- Settings model catalog loads all cards when switching to the tab.
- Settings save and list actions stay pinned in sticky headers.

## [0.4.0] - 2026-09-02

### Added

- Schedule detail drawer with editable prompt, title, sphere, chat, and
  agent fields.
- Built-in MCP datetime tools: `datetime_now`, `datetime_convert`,
  `datetime_add`.
- Model catalog on its own Settings tab, with vendor model-list refresh
  and SQLite-backed profile model cache.
- Session tab for read-only browsing of the `sessions` table.
- Desktop project catalog and memory management tools.
- `send_file` relay and project-scoped document delivery MCP.
- Optional display labels for allowed chats.
- Coarse live status on Telegram placeholders during long turns.
- Version and uptime on the status page; three-field form on first run.
- In-place long-term memory update via MCP and `/remember` (1200-char
  per-entry limit).
- CLI skip-permission flags injected on bypass spawn paths.
- Forwarded Telegram text prefixed with FYR source labels.

### Changed

- **BREAKING**: runtime configuration now lives in the SQLite database
  (`app_settings`, `chat_allowed`, `agents` tables), not `config.yaml`.
  The CLI/tray positional argument is now the database path instead of
  a config file path (foreground default: cwd-relative `telebrain.db`;
  tray default: `%APPDATA%\telebrain\telebrain.db`). An existing
  `config.yaml` next to the database path is imported once into the
  database on first open when no settings rows exist yet; after that,
  telebrain only reads SQLite and the YAML file can be deleted.
- `GET`/`PUT /settings/api/config` read and write the database instead
  of the config file: `source` is now `store` or `template` (was
  `file`/`template`), the `config` object no longer has a `database`
  field, and saving no longer writes a `.bak` backup file.
- Agent row from SQLite is applied when opening ACP sessions; spawn
  command and args bind to the CLI profile.
- Settings UI no longer exposes `mcp.token` or the permission-bypass
  toggle; project list is a summary list with expand-to-edit.
- Logs tab renamed to 日誌; tray uses the octopus app icon.
- Idle streamable HTTP MCP sessions are restored in memory.

### Fixed

- Schedule drawer: title stays fixed while body scrolls; save/close
  buttons pinned top-right.
- Vendor model-list CLI output parses correctly on Windows; refresh
  uses the configured command; `list_models` spawn hides the console
  window.
- Project settings tab layout is responsive; tray re-shows the settings
  window after hide.

## [0.3.0] - 2026-08-14

### Changed

- The desktop window is now an app shell with status and logs views,
  not just the settings form. Tray and setup-mode windows open
  `/?view=status` or `/?view=settings` instead of `/settings` only.
- Closing the desktop window from its title bar hides it to the tray
  instead of destroying it; the tray's exit item remains the only
  graceful shutdown path.
- The tray menu drops the items that opened `config.yaml` in a text
  editor and the log directory in Explorer — both are now reachable
  from inside the app shell. Left-clicking the tray icon opens the
  window; the menu is right-click only.
- `GET /settings/api/config` returns `ok: true` with a fillable
  template when the config file is missing or unreadable, instead of
  `ok: false`, so the settings form stays usable on a fresh install
  with no YAML present.

## [0.2.0] - 2026-08-13

### Changed

- **BREAKING (Windows)**: launching with no flags now starts tray mode.
  Foreground console mode requires the new `--console` flag. The
  installed shortcut passes no arguments, so the previous default sent
  users to a console window telling them to open the settings page
  instead of the GUI. `--tray` is still accepted.
- Tray mode's window/tray/event-loop stack now runs on Tauri v2
  instead of `tao` + `tray-icon` + `muda`. Entering setup mode (config
  missing/invalid, port conflict, or a runtime startup failure such as
  an invalid Telegram token) auto-opens and focuses a native settings
  window instead of showing a `MessageBoxW` dialog. Tray menu gains an
  「開啟設定頁」item.
- Windows packaging switches from Inno Setup to the Tauri/NSIS bundler
  (`scripts/package.ps1`). Installing over an existing Inno-installed
  version does not upgrade in place — the old install must be removed
  manually first.

### Fixed

- A runtime startup failure after `App::build` succeeds (e.g. an
  invalid Telegram token) now falls back to setup mode instead of
  exiting the whole process.
- The NSIS installer now uses `assets/icon.ico` instead of Tauri's
  default icon (`installerIcon` is a separate field from the app icon
  and was never set). The uninstaller icon still uses the default:
  `uninstallerIcon` is not recognized by the pinned tauri-cli 2.10.1
  and needs a CLI upgrade first.
