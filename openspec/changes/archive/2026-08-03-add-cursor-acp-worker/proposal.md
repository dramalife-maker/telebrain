## Why

telebrain 的 worker 目前實務上只驗證過 Claude Code ACP（`claude-agent-acp`）。使用者已有 Cursor 訂閱與 Cursor CLI（`agent acp`），希望能把 Cursor 當可派工的 worker，不必為同一類 coding 工作綁死單一 agent。現有 `AcpBackend` 帶有 Claude 專屬假設（mode id、無 authenticate、無 Cursor extension 處理），直接加 config 無法可靠運作。

## What Changes

- 讓 `agents` 可設定並啟用 Cursor CLI 作為 **worker**（`command: agent`、`args: [acp]`）
- 擴充 ACP client / backend，以 **agent profile** 吸收 Cursor 與 Claude 的協定差異（auth、session mode、resume、permission option、Cursor extension methods）
- Claude Code 路徑行為保持不變
- 更新 `config.example.yaml` 與 README，說明 Cursor worker 的安裝、登入前置條件與已知限制
- 補上針對 Cursor quirks 的單元測試，並記錄一次手動 spike 驗收項（auth + 基本 prompt）

## Capabilities

### New Capabilities

- `acp-agent-profiles`: ACP backend 依 agent profile 套用協定差異，且未宣告的 profile 不影響既有 Claude 行為
- `cursor-acp-worker`: Cursor CLI 可被設為 enabled worker，經 ACP 開 session、收串流、處理權限詢問，且不會因 Cursor blocking extension 而掛死

### Modified Capabilities

(none)

## Impact

- Affected specs: `acp-agent-profiles`, `cursor-acp-worker`（新建）
- Affected code:
  - Modified: `src/telebrain/agents/acp.py`, `src/telebrain/agents/base.py`, `src/telebrain/config.py`, `src/telebrain/__main__.py`, `config.example.yaml`, `README.md`, `tests/test_acp.py`
  - New: Cursor profile 相關模組或常數（路徑在 design 敲定；預期落在 `src/telebrain/agents/` 下）
  - Removed: (none)
- Dependencies: 本機需已安裝並登入 Cursor CLI（`agent`）；不新增 Python 套件除非現有 `acp` SDK 無法表達必要呼叫
