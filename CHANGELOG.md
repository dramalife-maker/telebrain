# Changelog

All notable changes to this project are documented here. Format follows
[Keep a Changelog](https://keepachangelog.com/en/1.0.0/); version numbers
match `Cargo.toml`.

## [Unreleased]

### Changed

- **BREAKING (Windows)**: launching with no flags now starts tray mode.
  Foreground console mode requires the new `--console` flag. The
  installed shortcut passes no arguments, so the previous default sent
  users to a console window telling them to open the settings page
  instead of the GUI. `--tray` is still accepted.

### Fixed

- The NSIS installer and uninstaller now use `assets/icon.ico` instead
  of Tauri's default icon (`installerIcon` / `uninstallerIcon` are
  separate from the app icon and were never set).

## [0.2.0] - 2026-08-13

### Changed

- `--tray` mode's window/tray/event-loop stack now runs on Tauri v2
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
