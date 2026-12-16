# desktop-self-update Specification

## Purpose

The tray build finds newer stable releases on GitHub, tells the user, and replaces itself after a verified download.

## Requirements

### Requirement: Update check against GitHub stable releases

The tray build SHALL check the latest stable GitHub Release once shortly after startup and every hour afterwards while automatic checking is enabled. Draft and prerelease releases SHALL be treated as no release. A 404 response SHALL mean the current version is up to date. A network error SHALL keep the last successful result and record the error. A build whose version is `dev` SHALL report the `disabled` state and SHALL NOT check.

#### Scenario: Newer release found

- **WHEN** the current version is 0.16.0 and the latest stable release is v0.16.1
- **THEN** the update state is `available` with latest version 0.16.1 and the release notes

#### Scenario: Prerelease ignored

- **WHEN** the latest release endpoint returns a prerelease v0.17.0-rc1
- **THEN** the update state is `idle` and no newer version is reported

#### Scenario: Network error keeps last result

- **WHEN** a previous check found 0.16.1 and the next check fails with a network error
- **THEN** latest version stays 0.16.1 and the error code is `network`

#### Scenario: Hourly check

- **WHEN** automatic checking is enabled and the startup check has run
- **THEN** the next scheduled check runs one hour later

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
source: update-check-hourly
updated: 2026-12-06
code:
  - scripts/test-mini.cjs
  - views/mini/todos.js
  - services/desktop/selfupdate/schedule.go
  - go.work.sum
  - views/mini/mini.css
  - CHANGELOG.md
tests:
  - services/desktop/selfupdate/schedule_test.go
-->

---
### Requirement: Update notice in the console

When an update is available and not skipped, the console version label SHALL show a "有新版" marker, and the top bar SHALL show a solid accent-colored pill button between the runtime status and the assistant button. The pill SHALL read `有新版 v<version>` with a download icon while the state is `available`, `下載中 <n>%` while `downloading`, and `重新啟動並更新` while `ready`; choosing it SHALL act in place as required by "Top bar pill acts in place" and SHALL NOT navigate. The pill SHALL be hidden in every other state and when the latest version is skipped. The settings page SHALL have an 更新 section in the 系統 group showing the current version, latest version, last check time, state, the release notes formatted like the changelog dialog, the 自動檢查更新 toggle, and the buttons 檢查更新, 下載, 重新啟動並更新 and 略過這一版, each enabled only in the states where it applies.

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

##### Example: pill text by state

| State | Skipped | Pill |
| ----- | ------- | ---- |
| available | no | 有新版 v0.18.0 |
| downloading (42%) | no | 下載中 42% |
| ready | no | 重新啟動並更新 |
| available | yes (0.18.0) | hidden |
| idle | no | hidden |
| error | no | hidden |


<!-- @trace
source: update-pill-actions
updated: 2026-12-09
code:
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/js/settings/updates.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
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

---
### Requirement: Top bar pill acts in place

Choosing the top bar update pill SHALL NOT navigate. When it reads `有新版 v<version>` it SHALL start the download as the update section does and then show the download progress; while it reads `下載中 N%` choosing it SHALL do nothing, with the tooltip `下載中，完成後按一下重新啟動`; when it reads `重新啟動並更新` it SHALL restart as the update section does, first changing to `重新啟動中…` and becoming disabled. A second choice while a request is in flight SHALL be ignored. A failed action SHALL show `更新失敗` with the error as the tooltip for 3 seconds and then return to the current state. The update section in settings SHALL keep its actions.

#### Scenario: Available version downloads in place

- **GIVEN** the pill reads `有新版 v0.26.0` while the inbox is open
- **WHEN** the operator chooses it
- **THEN** the download request is sent once, the inbox stays open, and the pill shows `下載中 0%`

#### Scenario: Ready update restarts in place

- **GIVEN** the pill reads `重新啟動並更新`
- **WHEN** the operator chooses it
- **THEN** the restart request is sent, the page does not navigate, and the pill reads `重新啟動中…` and is disabled

#### Scenario: Failed download recovers

- **WHEN** the download request fails
- **THEN** the pill reads `更新失敗` for 3 seconds and then `有新版 v0.26.0` again

<!-- @trace
source: update-pill-actions
updated: 2026-12-09
code:
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/js/settings/updates.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
-->

---
### Requirement: Signed releases

A build with a release public key SHALL take a release only when its executable asset has a sidecar asset named `<executable>.sig` whose content is the base64 ed25519 signature, by that key, of the executable's line of `checksums.txt`: the lowercase hex SHA256, two spaces and the file name. A release without that sidecar, or with a sidecar that does not verify, SHALL be refused at check time with error `signature_invalid`. A build without a release public key SHALL ignore the sidecar and verify the SHA256 alone. The command `telebrain release keygen <file>` SHALL write a new private key to a file that does not exist yet and print the public key; `telebrain release sign --key <file> <files>...` SHALL write the sidecar of each file, and SHALL refuse a key whose public key is not the one the build pins.

#### Scenario: Signed release installs

- **GIVEN** a build with a release public key and a newer release whose executable has a sidecar signed by that key
- **WHEN** the update is checked and downloaded
- **THEN** the state is `available` and then `ready`

#### Scenario: Unsigned release refused

- **GIVEN** a build with a release public key
- **WHEN** the newer release has no sidecar, a malformed one, one signed by another key, or one that signs the file name of an older version
- **THEN** the check fails with error `signature_invalid` and the state is not `available`

#### Scenario: Build without a key ignores the signature

- **GIVEN** a build without a release public key and a newer release whose executable has a sidecar
- **WHEN** the update is checked and downloaded
- **THEN** the state is `available` and then `ready`


<!-- @trace
source: release-signature
updated: 2026-12-16
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/release/cmd.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/key.go
  - services/desktop/selfupdate/release_key.go
  - services/desktop/selfupdate/source.go
tests:
  - cmd/release/sign_command_test.go
  - cmd/release/sign_command_updatetest_test.go
  - services/desktop/selfupdate/default_source_test.go
  - services/desktop/selfupdate/export_test.go
  - services/desktop/selfupdate/signature_test.go
  - services/desktop/selfupdate/test_key_updatetest_test.go
-->

---
### Requirement: The published build always wants the release key

The release public key in the source SHALL NOT be blank, and the default update source of a build without the `updatetest` tag SHALL carry it; such a build SHALL NOT read any environment variable for a key. Only a build with the `updatetest` tag SHALL take another public key, from `TELEBRAIN_UPDATE_TEST_KEY`, and only while `TELEBRAIN_UPDATE_TEST_API` names a loopback address; with that key the update check and `telebrain release sign` SHALL use it instead of the release key. A malformed test key SHALL be an error and SHALL NOT fall back to accepting unsigned releases.

#### Scenario: Normal build keeps the release key

- **GIVEN** a build without the `updatetest` tag and both test variables set
- **WHEN** its default update source is read
- **THEN** its public key is the release public key of the source, which is not blank

#### Scenario: Test build takes the test key on loopback only

- **GIVEN** a build with the `updatetest` tag and `TELEBRAIN_UPDATE_TEST_KEY` set
- **WHEN** `TELEBRAIN_UPDATE_TEST_API` is a loopback address, then blank
- **THEN** the source wants the test key first, and the release key second

<!-- @trace
source: release-signature
updated: 2026-12-16
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/release/cmd.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/key.go
  - services/desktop/selfupdate/release_key.go
  - services/desktop/selfupdate/source.go
tests:
  - cmd/release/sign_command_test.go
  - cmd/release/sign_command_updatetest_test.go
  - services/desktop/selfupdate/default_source_test.go
  - services/desktop/selfupdate/export_test.go
  - services/desktop/selfupdate/signature_test.go
  - services/desktop/selfupdate/test_key_updatetest_test.go
-->