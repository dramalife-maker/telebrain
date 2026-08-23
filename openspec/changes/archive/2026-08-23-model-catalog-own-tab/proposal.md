## Why

桌面設定的 Agent 分類把四個 profile 的模型清單和 Agent 目錄編輯器疊在同一頁。CLI 刷新後清單很長，捲動會把 Agent 列推到畫面外，操作者無法同時看清單與編輯 Agent。

## What Changes

- 設定工具左側內部分類從四個改為五個：聊天、大腦、Agent、模型、系統。
- 把現有 `#model-catalog` 整塊從 Agent 分類移到新的「模型」分類；Agent 分類只留 Agent 目錄編輯器。
- `claude-code` 自動載入快取清單的時機改為「模型」分類變成作用中，不再綁 Agent 分類。
- 刷新、啟用切換、下拉選單只列 enabled 模型等既有行為不變。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`：設定內部分類改為五個；模型清單改由獨立「模型」分類承載。
- `desktop-app-shell`：Settings 工具內含分類清單補上模型分類。

## Impact

- Affected specs: settings-web-ui, desktop-app-shell
- Affected code:
  - Modified: src/settings/page.html, src/settings/tests.rs
  - New: （無）
  - Removed: （無）
