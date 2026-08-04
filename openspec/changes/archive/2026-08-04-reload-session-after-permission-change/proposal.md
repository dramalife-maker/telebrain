## Why

使用者以 `/project writable` 改完專案權限後，大腦常駐 session 仍帶著先前對話脈絡（例如剛被拒絕寫入、專案清單顯示唯讀）。目前只能等 `session_reset_after_hours` 到期，或重啟 telebrain／關掉對話再回來，體驗差。需要一則確定性指令，讓使用者立刻重開大腦 session。

## What Changes

- 新增 Telegram slash 指令（建議 `/reload`），強制關閉並重新開啟大腦 ACP session（含新 briefing）
- `/help` 與 README 列出該指令與用途（改完專案權限後清空大腦上下文）
- 指令路徑維持不進大腦；回覆確認 session 已重載
- 補單元／整合測試覆蓋指令解析與 session 重開行為

## Capabilities

### New Capabilities

- `brain-session-reload`: 使用者可透過 slash 指令強制重載大腦常駐 session，無需重啟程序或等待逾時

### Modified Capabilities

(none)

## Impact

- Affected specs: `brain-session-reload`（新建）
- Affected code:
  - Modified: `src/telebrain/commands.py`, `src/telebrain/brain.py`, `src/telebrain/__main__.py`, `README.md`, `tests/test_commands.py`
  - New: 大腦重載相關測試（預期 `tests/test_brain.py` 或既有 brain 測試檔擴充）
  - Removed: (none)
