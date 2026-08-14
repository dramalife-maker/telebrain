## Why

狀態頁只有「設定模式／服務運行中」兩行，裝完或排查時看不到版本、跑了多久。桌面殼已有狀態工具，下一步是把這頁補到能一眼判斷「哪個版本、是否還活著、為什麼卡在設定」。

## What Changes

- `GET /api/status` 增加 `version`（編譯進 binary 的套件版本）與 `uptime_seconds`（本 process 已運行秒數）
- 狀態頁顯示版本、可讀的運行時間、模式；設定模式時把原因標成「原因」區塊（不做 Telegram／大腦／排程分燈）
- 既有 `mode`／`reason` 語意不變

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `desktop-app-shell`: 狀態摘要補版本與運行時間；狀態頁版面整理

## Impact

- Affected specs: `desktop-app-shell`
- Affected code:
  - New: （無）
  - Modified: `src/settings/state.rs`, `src/settings/handlers.rs`, `src/settings/page.html`, `src/settings/tests.rs`, `src/main.rs`（必要時傳入 started_at）
  - Removed: （無）

