## MODIFIED Requirements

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

## ADDED Requirements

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