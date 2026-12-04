# desktop-self-update Specification

## Purpose

The tray build finds newer stable releases on GitHub, tells the user, and replaces itself after a verified download.

## Requirements

### Requirement: Update check against GitHub stable releases

The tray build SHALL check the latest stable GitHub Release once shortly after startup and every 6 hours afterwards while automatic checking is enabled. Draft and prerelease releases SHALL be treated as no release. A 404 response SHALL mean the current version is up to date. A network error SHALL keep the last successful result and record the error. A build whose version is `dev` SHALL report the `disabled` state and SHALL NOT check.

#### Scenario: Newer release found

- **WHEN** the current version is 0.16.0 and the latest stable release is v0.16.1
- **THEN** the update state is `available` with latest version 0.16.1 and the release notes

#### Scenario: Prerelease ignored

- **WHEN** the latest release endpoint returns a prerelease v0.17.0-rc1
- **THEN** the update state is `idle` and no newer version is reported

#### Scenario: Network error keeps last result

- **WHEN** a previous check found 0.16.1 and the next check fails with a network error
- **THEN** latest version stays 0.16.1 and the error code is `network`

#### Scenario: Automatic check disabled

- **WHEN** automatic checking is turned off
- **THEN** no scheduled check runs, and a manual check still runs

##### Example: version comparison

| Current | Latest release | Skipped | State |
| ------- | -------------- | ------- | ----- |
| 0.16.0 | v0.16.1 | (empty) | available |
| 0.16.0 | v0.16.0 | (empty) | idle |
| 0.16.0 | v0.16.1 | 0.16.1 | idle |
| 0.16.0 | v0.16.2 | 0.16.1 | available |
| dev | v0.16.1 | (empty) | disabled |


<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->

---
### Requirement: Update notice in the console

When an update is available and not skipped, the console version label SHALL show a "有新版" marker. The settings page SHALL have an 更新 section in the 系統 group showing the current version, latest version, last check time, state, the release notes formatted like the changelog dialog, the 自動檢查更新 toggle, and the buttons 檢查更新, 下載, 重新啟動並更新 and 略過這一版, each enabled only in the states where it applies.

#### Scenario: Marker shown

- **WHEN** the status reports an update available
- **THEN** the version label shows the 有新版 marker

#### Scenario: Notes rendered as text

- **WHEN** the release notes contain `<b>x</b>`
- **THEN** the 更新 section shows the literal text `<b>x</b>`

#### Scenario: Notes formatted like the changelog

- **WHEN** the release notes are `### Changed` followed by the lines `- 按鈕改成圖示` and `- 搜尋框一致`
- **THEN** the 更新 section shows a `Changed` section heading styled like the changelog dialog and a list of the two items, without the `###` and `-` markers

#### Scenario: Skip hides the marker

- **WHEN** the user clicks 略過這一版 for 0.16.1
- **THEN** the marker disappears and stays hidden until a release newer than 0.16.1 is found


<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->

---
### Requirement: Verified download and self-replacement

Downloading SHALL fetch the single matching executable asset and verify its SHA256 against `checksums.txt` before the state becomes `ready`. A mismatch SHALL discard the download and report `checksum_mismatch`. 重新啟動並更新 SHALL quit the app and let the same executable, started in updater helper mode, replace the old executable and start the new version; if replacement or launch fails, the helper SHALL restore the previous executable from its `.bak` copy and start it. The helper mode check SHALL run before any logging, database, port or single-instance setup.

#### Scenario: Checksum mismatch

- **WHEN** the downloaded file hash differs from the `checksums.txt` entry
- **THEN** the state returns to `available` with error `checksum_mismatch` and no file is staged

#### Scenario: Replacement fails

- **WHEN** the helper cannot start the new executable
- **THEN** the previous executable is restored from `.bak` and started


<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->

---
### Requirement: Restart refused while work is running

重新啟動並更新 SHALL be refused with code `update_busy` and the kind of work named when any conversation, topic or advice turn, advice discussion, external sync, agent schedule run or followup run is running. The download stays `ready`.

#### Scenario: Conversation turn running

- **WHEN** a main conversation turn is in progress and the user clicks 重新啟動並更新
- **THEN** the request is refused with `update_busy` naming the conversation, and the app keeps running


<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->

---
### Requirement: Update API is local-only

The update API SHALL accept only same-origin loopback requests through the existing same-origin middleware.

#### Scenario: Cross-origin request refused

- **WHEN** a request to the update API carries a foreign Origin
- **THEN** it is refused and no update action runs


<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->

---
### Requirement: Update settings persist

The skipped version and the automatic-check toggle SHALL be stored as app settings `state.update_skipped_version` (default empty) and `state.update_auto_check` (default true) and survive restarts.

#### Scenario: Toggle survives restart

- **WHEN** the user turns automatic checking off and restarts the app
- **THEN** automatic checking is still off


<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->

---
### Requirement: Previous version kept for manual rollback

Before 重新啟動並更新 hands over to the updater helper, the running executable SHALL be copied beside itself as `<name>.prev.exe` (for `telebrain-desktop.exe`, `telebrain-desktop.prev.exe`), replacing any earlier copy. A failed copy SHALL refuse the restart with code `update_backup_failed` and keep the state `ready`. The 更新 section SHALL show the path of this copy after an update.

#### Scenario: Copy made before restart

- **WHEN** the user clicks 重新啟動並更新 for 0.16.1 while running 0.16.0
- **THEN** `telebrain-desktop.prev.exe` beside the executable is the 0.16.0 executable before the helper starts

#### Scenario: Copy fails

- **WHEN** the copy cannot be written
- **THEN** the restart is refused with `update_backup_failed` and the app keeps running

<!-- @trace
source: auto-update
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - telebrain-desktop.exe~
  - views/css/pages.css
  - views/index.html
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - controllers/selfupdate/controller_test.go
  - database/repository/update_preferences_test.go
  - domain/settings/registry_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/scheduler_test.go
-->