## MODIFIED Requirements

### Requirement: Update notice in the console

When an update is available and not skipped, the console version label SHALL show a "有新版" marker, and the top bar SHALL show a solid accent-colored pill button between the runtime status and the assistant button. The pill SHALL read `有新版 v<version>` with a download icon while the state is `available`, `下載中 <n>%` while `downloading`, and `重新啟動並更新` while `ready`; choosing it SHALL open Settings › 更新 and SHALL NOT start a download or restart by itself. The pill SHALL be hidden in every other state and when the latest version is skipped. The settings page SHALL have an 更新 section in the 系統 group showing the current version, latest version, last check time, state, the release notes formatted like the changelog dialog, the 自動檢查更新 toggle, and the buttons 檢查更新, 下載, 重新啟動並更新 and 略過這一版, each enabled only in the states where it applies.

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

#### Scenario: Top bar pill opens the update section

- **GIVEN** version 0.18.0 is available and not skipped
- **WHEN** the operator chooses the top bar pill reading `有新版 v0.18.0`
- **THEN** Settings › 更新 opens and no download request is sent

##### Example: pill text by state

| State | Skipped | Pill |
| ----- | ------- | ---- |
| available | no | 有新版 v0.18.0 |
| downloading (42%) | no | 下載中 42% |
| ready | no | 重新啟動並更新 |
| available | yes (0.18.0) | hidden |
| idle | no | hidden |
| error | no | hidden |

