## Why

`advice-brain-read-access` 只讓 claude-code 大腦在建議討論時讀專案；kiro、cursor 因讀檔不經 telebrain 權限詢問、無法限制範圍而不開放，連「可讀專案」的提示都不給。使用者要求：攔不住就攔不住，所有大腦都要能在建議討論時讀專案。

## What Changes

- 建議討論輪次（session 未綁專案時）對所有大腦 profile 都登記讀取範圍並在 prompt 附上可讀專案清單與「只能讀、不能改」說明，移除「僅 claude-code」的限制與相關 log。
- 會詢問權限的 agent：沿用既有 gate（唯讀、限已啟用專案、拒絕並稽核）。
- 不詢問權限的 agent（kiro 帶 `--trust-all-tools`、cursor）：只有提示，沒有技術強制；行為與它們在一般對話中既有的權限狀態相同。
- 實測 codex 與 agy 在 Auto 模式下的權限詢問與 `PermissionAsk.raw` 路徑欄位；若它們會詢問且路徑在不同欄位，補進 `ask_paths`，避免合法讀取因判斷不出路徑被拒。

## Non-Goals (optional)

- 不改 kiro 的 `--trust-all-tools` 或 cursor 的啟動參數（不改一般對話行為）。
- 不收緊一般對話的權限檢查。
- 綁定專案的 session 維持 `ProjectGate`、不附可讀說明。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-advice-thread`: 建議討論讀取專案的提示對所有大腦 profile 開放；限制僅適用於會詢問權限的 agent。

## Impact

- Affected specs: `inbox-advice-thread`
- Affected code:
  - Modified: src/brain.rs（移除 claude-code 限制、`ask_paths` 補 codex／agy 欄位）
  - Modified: src/brain.rs 測試
