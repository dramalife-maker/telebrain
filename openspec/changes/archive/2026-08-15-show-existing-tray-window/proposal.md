## Why

標題列關閉會把設定頁視窗藏起來，但 tray 再開仍「先銷毀再建」。`close()` 尚未真正拿掉 label `settings` 時就立刻 `build()`，Tauri 回 already exists，使用者看到「建立設定頁視窗失敗」。再開應把既有（含隱藏）視窗顯示出來並聚焦，不要再建一扇同 label 的窗。

## What Changes

- `show_settings_window`：label `settings` 已存在時改為 `show` + 聚焦（必要時 navigate 到當下共享 URL），不再 `close()` 再建
- 僅在沒有既有視窗時才 `WebviewWindowBuilder::build()`
- 拿掉「程式重建允許銷毀」旗標與對應測試；標題列 X 仍 hide
- 更新 `windows-tray-mode`：再開必須復用既有視窗，不得因 label 衝突失敗

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `windows-tray-mode`: 藏窗後再開改為顯示既有視窗，不再銷毀再建

## Impact

- Affected specs: `windows-tray-mode`
- Affected code:
  - New: （無）
  - Modified: `src/tray/window.rs`
  - Removed: （無）
