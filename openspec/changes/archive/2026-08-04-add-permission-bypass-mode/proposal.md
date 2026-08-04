## Why

目前每次 worker session 觸發 `Decision.ASK`（包含改 telebrain 自己原始碼的 `is_self` 特例），使用者都要在聊天室裡逐一點允許/拒絕。連續交辦多個任務、或做一次性大重構時，這個逐次確認會變成明顯的操作摩擦。需要一個使用者可以主動、明確開啟的全域開關，讓 CHAT 觸發下原本會 `ASK` 的動作直接放行，同時保留足夠的視覺提示與事後可追溯性，避免忘記關掉造成長期曝險。

## What Changes

- 新增 `/bypass on|off` 指令（比照既有 `/reload` 的處理方式：在 `__main__.py` 特殊處理、不進 `commands.run` 的 DB 路徑、不經大腦），切換一個存在記憶體裡的全域旗標。此旗標只能透過這個確定性指令切換，大腦本身無法呼叫任何工具去開它。
- Process 重新啟動時，旗標一律重置——除非 `config.yaml` 設定了開機預設值（見下一項）。
- `src/telebrain/config.py` 新增 `PermissionsConfig`（`bypass_default: bool = False`），掛在 `Config.permissions` 底下；`Config.permissions` 未設定時視同全部使用預設值。開機時若 `bypass_default` 為 `true`，把記憶體旗標初始化為 on，並且**強制**：(a) 在 log 印出明顯警告、(b) 對 `chat.group_id` 送出第一則警告訊息，說明 bypass 是透過設定檔開機自動啟用的。
- `src/telebrain/permissions.py` 的 `decide()` 簽章擴充：`Context` 新增 `bypass: bool = False` 欄位。當 `bypass` 為 `True` 且原本的判斷結果會是 `Decision.ASK`（含 `is_self` 情境），改回傳 `Decision.ALLOW`；`Decision.DENY` 的情境不受影響。
- `src/telebrain/executor.py` 的 `on_permission` 建構 `Context` 時帶入目前的全域旗標值；bypass 生效期間：
  - run 的狀態訊息（`_header` 或狀態列前綴）加上 `⚠️ Bypass` 標記。
  - `audit` 記錄裡，因 bypass 而自動放行的項目標成 `[Bypass 允許]`，跟原本使用者親自允許的 `[允許]` 區分開來。
- 不加任何逾時/閒置自動關閉機制；也不做二次確認——`/bypass on` 跟 `/bypass off` 都是單行指令立即生效，跟 `/project writable` 一致的操作門檻。
- `src/telebrain/brain.py` 的 `_gate` 依 `ask.kind` 分流：MCP 工具呼叫（`kind == "other"`）沿用現有白名單，不受 bypass 影響；其他 kind（大腦背後的 agent CLI 本身就有的 read/edit/execute 等工具，目前一律被 `_gate` 拒絕）在 bypass 開啟時直接放行、bypass 關閉時維持現狀（拒絕，要改檔跑指令仍得走 `dispatch` 派工給 worker）。跟 worker 共用同一個全域 `/bypass` 旗標，大腦不另外設獨立開關，不做專案宣告或交叉驗證——bypass 開著就是全部放行，這是刻意的簡化。

## Capabilities

### New Capabilities

- `permission-bypass-mode`: 全域 bypass 開關的指令介面、開機預設值、`decide()` 整合、以及執行期間的視覺提示與稽核標記

### Modified Capabilities

(none)

## Impact

- Affected specs: `permission-bypass-mode`（新增）
- Affected code:
  - Modified: src/telebrain/permissions.py
  - Modified: src/telebrain/commands.py
  - Modified: src/telebrain/executor.py
  - Modified: src/telebrain/brain.py
  - Modified: src/telebrain/config.py
  - Modified: src/telebrain/__main__.py
  - Modified: config.example.yaml
  - Modified: README.md
  - Modified: tests/test_permissions.py
  - Modified: tests/test_executor.py
  - Modified: tests/test_brain.py
  - Modified: tests/test_config.py
  - Modified: tests/test_commands.py
  - Modified: tests/test_main.py
