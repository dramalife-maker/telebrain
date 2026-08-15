## Why

長期記憶目前只能用 Telegram `/remember` 或大腦 MCP 工具管理；桌面 app 沒有入口。調整偏好或約束時要繞回聊天，不如在桌面直接改文字快。桌面殼已有狀態／紀錄／設定，記憶是下一個合理的管理工具。

## What Changes

- 桌面左欄新增第四個工具「記憶」：列表、新增、刪除、就地改文字
- 列表為管理員視角：顯示全部記憶（全域 + 各 chat/thread），標示範圍
- 新增可選全域或指定 chat_id／thread_id；改文字只改 `content`，不改範圍
- 新增 loopback REST（同設定頁同源守衛）：list／add／update／remove
- userdata 新增 `update_memory`（僅 content）與管理員用的全表列表／按 id 刪除
- 設定模式或 DB 不可用時，記憶工具顯示提示，不假裝可寫

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `desktop-app-shell`: 左欄工具改為狀態／紀錄／記憶／設定；記憶工具的 UI 行為
- `explicit-long-term-memory`: 支援就地更新 content；桌面管理員可列表／刪除任意列（仍受字數與筆數上限）

## Impact

- Affected specs: `desktop-app-shell`, `explicit-long-term-memory`
- Affected code:
  - New: （無獨立模組必要時可擴充 settings handlers）
  - Modified: `src/settings/page.html`, `src/settings/handlers.rs`, `src/settings/state.rs`, `src/settings/tests.rs`, `src/db/userdata.rs`, `src/main.rs`
  - Removed: （無）
