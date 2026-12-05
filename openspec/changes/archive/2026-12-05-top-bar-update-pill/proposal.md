## Why

有新版時只有右下角版本標籤旁的小標示，擁有者實測覺得很難發現。擁有者在原型 `update-notice` 選了 A1：頂端列的實心藍色膠囊。

## What Changes

- 頂端列右側（狀態與助理按鈕之間）在有新版且未略過時顯示實心藍色膠囊按鈕「⬇ 有新版 v<版號>」，點擊跳到設定 → 更新。
- 下載中顯示「下載中 <n>%」，下載完成顯示「重新啟動並更新」，點擊同樣跳到設定 → 更新。
- 略過這一版、更新完成、或自動更新判定已是最新時隱藏。
- 右下角版本標籤的小標示保留。

## Non-Goals

- 不做 Windows 系統通知、系統匣紅點。
- 膠囊不直接觸發下載或重啟，只導到設定 → 更新。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `desktop-self-update`: 「Update notice in the console」新增頂端列新版膠囊。

## Impact

- Affected specs: desktop-self-update
- Affected code: views/index.html, views/css/shell.css, views/js/shell/status.js, views/js/settings/updates.js, scripts/test-views.cjs, CHANGELOG.md

