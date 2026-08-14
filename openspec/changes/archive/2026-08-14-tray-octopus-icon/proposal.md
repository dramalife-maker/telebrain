## Why

tray 通知區還在用藍方塊 placeholder，但 installer／exe 已是章魚圖示。桌面 app 品牌不一致，使用者也不容易認出 telebrain。

## What Changes

- tray icon 改用應用程式預設圖示（`assets/icon.ico`，與 bundle／installer 同一份）
- 移除 `placeholder_icon()` 純色方塊

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `windows-tray-mode`: tray 圖示改為與安裝包相同的章魚圖示

## Impact

- Affected specs: `windows-tray-mode`
- Affected code:
  - New: （無）
  - Modified: `src/tray/mod.rs`
  - Removed: （無；不新增圖檔，沿用 `assets/icon.ico`）

