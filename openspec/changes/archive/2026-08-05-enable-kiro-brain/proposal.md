## Why

Kiro CLI 已可當 worker，但文件仍寫 `brain.agent` 不支援 kiro——缺的是 MCP 注入與權限閘道的實機驗證。本機 spike（`scripts/spike_kiro_brain.py`）已確認：Kiro 能開空 cwd brain session、注入並看見 telebrain MCP 工具，且在放行權限後可成功呼叫 `project_list`。要正式支援，必須把 Kiro 特有的 permission title／kind 形態納入大腦閘道，處理 Windows 上 `kiro-cli` 指令解析，並避開 Kiro 內建 session tracker 與 telebrain `todo_*` 的裸名撞名。

## What Changes

- 允許 `brain.agent` 指向 `profile: kiro` 的 enabled catalog entry
- 擴充大腦 MCP 權限白名單與閘道判斷：承認 Kiro 實測 title 形態 `Running: @<server>/<tool>`（以及 bare tool name），且在 title 命中白名單時即使 `kind` 為空字串也放行（Kiro spike：`kind=''`）
- Windows：`AcpBackend` 的 command 解析不得把僅有 `.exe` 的 CLI（如 `kiro-cli`）錯誤補成不存在的 `.cmd`
- **BREAKING**：telebrain 個人待辦 MCP 工具整組改名——`todo_add` / `todo_list` / `todo_complete` / `todo_cancel` → `mytodo_add` / `mytodo_list` / `mytodo_complete` / `mytodo_cancel`（方法名、MCP 註冊名、briefing／文件／測試一併更新），消除與 Kiro 內建 `todo_list` 的 shadow
- 更新 `README.md` / `config.example.yaml`：文件化 Kiro 可當 brain；記載 mytodo 改名
- 保留人工回歸腳本 `scripts/spike_kiro_brain.py`（驗收含 `mytodo_list` 可被 Kiro 呼叫）

## Capabilities

### New Capabilities

- `kiro-acp-brain`：Kiro 可作為常駐大腦——MCP 注入、權限 title／kind 對齊、Windows 指令解析、`mytodo_*` 改名、設定與文件支援

### Modified Capabilities

- `kiro-acp-worker`：文件需求改為允許 `brain.agent` 使用 Kiro；worker 行為本身不變

## Impact

- Affected specs: `kiro-acp-brain`（新增）、`kiro-acp-worker`（修改）
- Affected code:
  - Modified:
    - src/telebrain/mcp/tools.py
    - src/telebrain/mcp/server.py
    - src/telebrain/brain.py
    - src/telebrain/agents/acp.py
    - README.md
    - config.example.yaml
    - tests/test_brain.py
    - tests/test_mcp_tools.py
    - tests/test_acp.py
    - tests/test_config.py
    - scripts/spike_cursor_brain.py
    - scripts/spike_kiro_brain.py
  - New: (none required beyond existing spike script updates)
  - Removed: (none；舊 `todo_*` 工具名自 MCP surface 消失)
