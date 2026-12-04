## Why

擁有者實測 Agent 頁時常常只改一點就要存，但設定頁底部只有「儲存並套用」，每次存檔都要確認重啟 telebrain，頻繁重啟打斷工作。伺服器已經記錄「已儲存未套用」狀態，缺的只是一個只存檔的按鈕。

## What Changes

- 設定頁與心跳區的底部條新增「儲存」按鈕：只存檔、不重啟，存完底部條改為「已儲存 · 待套用」並列出待套用的分組。
- 底部條在沒有未存變更、只有待套用時，主按鈕顯示「套用」，按下仍走既有的重啟確認對話框。
- 「儲存並套用」的行為不變。

## Non-Goals

- 不改哪些設定需要重啟、哪些立即生效。
- 不自動在閒置時重啟。
- Agent 頁抽屜的記憶與 skill 儲存原本就不需重啟，不變。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `settings-web-ui`: 「Settings save bar and pending notice」新增只儲存的「儲存」按鈕與只剩待套用時的「套用」按鈕。

## Impact

- Affected specs: settings-web-ui
- Affected code: views/index.html、views/js/settings/state.js、views/js/settings/actions.js、views/js/settings/readfirst.js、scripts/test-views.cjs、CHANGELOG.md

