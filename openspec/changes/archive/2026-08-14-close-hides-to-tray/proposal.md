## Why

桌面視窗右上角關閉目前會把視窗銷掉。使用者以為 app 關了；即使 process 因 `prevent_exit` 還在 tray，也不像「縮到工具列」。關閉鈕應藏窗、服務繼續跑，之後從 tray 再開。

## What Changes

- 標題列關閉（X）只把視窗藏起來，不結束 process，tray 圖示與 Telegram／大腦／排程繼續
- 之後「開啟視窗」或左鍵 tray 可再打開
- 真正結束仍只有 tray「結束」（既有 graceful shutdown）
- 既有 `ExitRequested` + `prevent_exit`（無 exit code）保留當後盾，避免藏窗失敗時誤殺 process

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `windows-tray-mode`: 關閉視窗改為藏到 tray，不視為退出

## Impact

- Affected specs: `windows-tray-mode`
- Affected code:
  - New: （無）
  - Modified: `src/tray/window.rs`
  - Removed: （無）

