# Changelog

All notable changes to this project are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/en/1.0.0/); version numbers
match `Cargo.toml`.

## [Unreleased]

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
- `permissions.bypass_default` is documented as a database-backed
  setting, editable from the settings page; no YAML edit required.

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
