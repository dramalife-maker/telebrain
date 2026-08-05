## Context

Kiro worker profile 已存在（`auth_method_id=None`、ASK→`kiro_default`、`load_session`）。大腦權限閘道目前：
- 白名單 title 含 Claude（`mcp__server__tool`）與 Cursor（`server-tool: tool`）形態
- 僅當 `ask.kind == "other"` 才走白名單；其他 kind 看 bypass

本機 spike 結果（`scripts/spike_kiro_brain.py`，kiro-cli-chat 2.16.0）：
1. `command: kiro-cli` 經 `_resolve_command` 變成 `kiro-cli.cmd` → `FileNotFoundError`；改 `kiro-cli.exe` 後 session 可開
2. MCP HTTP 注入成功；模型可見 telebrain 工具（以 description「MCP tool from telebrain」辨識；名稱不帶 `mcp__` 前綴）
3. 呼叫 `project_list` 時 permission：`kind=''`、`title='Running: @telebrain/project_list'`；現有閘道會因非 `other` 而拒絕
4. 放行該 title 後工具成功回傳
5. Kiro 內建 session task tracker 與 telebrain 的 `todo_list` 撞名，模型回報 telebrain 的 `todo_list` 被 shadow、看不到——已決定整組待辦工具改名為 `mytodo_*`

## Goals / Non-Goals

**Goals:**

- 操作者可把 `brain.agent` 設成 enabled 的 Kiro catalog key，大腦能開 session、注入 MCP、完成權限放行與執行（含列出待辦）
- 閘道在 title 命中允許集合時，不依賴 `kind == "other"`（相容 Kiro 空 kind）
- Windows 上 `kiro-cli`（無副檔名）可正確啟動
- **BREAKING**：MCP／Tools 表面將 `todo_*` 整組改為 `mytodo_*`，消除與 Kiro 內建 `todo_list` 的裸名 shadow
- 文件解鎖並記載 mytodo 改名

**Non-Goals:**

- 不實作 Kiro 專屬 blocking extension 轉發
- 不預設把 `brain.agent` 改成 kiro
- 不清掉 Kiro 可能同時看見的使用者層級其他 MCP；brain 注入清單仍由 telebrain 控制
- 不保留舊 `todo_*` MCP 名稱別名（一次切換，不做雙名過渡）

## Decisions

### 閘道：先比對 title 白名單，再分 kind

將 `_gate` 改為：若 `ask.title` 落在 `_allowed_titles` 則放行（不要求 kind 為 `other`）。其餘非白名單 title：若 kind 顯示為 MCP-tool kind（`other`）則拒絕；其他 kind 仍走既有 bypass 規則。

替代方案「只擴充 title 仍要求 kind==other」無法通過 Kiro spike（kind 為空）。

### `permission_titles` 擴充 Kiro 形態

為每個 `(server, tool)` 額外加入至少：
- `Running: @<server>/<tool>`（spike 實測 permission title）
- `@<server>/<tool>`
- bare `<tool>`（僅對白名單 tool 名稱精確相等）

### 個人待辦 MCP 整組改名為 `mytodo_*`

使用者決定用 `mytodo` 前綴避開 Kiro 內建 tracker。對應：

| 舊名 | 新名 |
| ---- | ---- |
| `todo_add` | `mytodo_add` |
| `todo_list` | `mytodo_list` |
| `todo_complete` | `mytodo_complete` |
| `todo_cancel` | `mytodo_cancel` |

涵蓋：`Tools` 方法名、`TOOL_NAMES`、MCP 註冊、大腦 briefing／權限白名單、單元測試、spike 腳本、README。不做舊名 alias。

替代方案「只改 `todo_list`」會讓命名不一致（list 與 add 前綴分裂），不採用。

### Windows command 解析：無副檔名時優先讓 OS/PATH 解析，或補 `.exe` 回退

`_resolve_command` 現況強制 `.cmd`。改為：Windows 且無副檔名時，若不存在 `command.cmd` 則保留原名（交 PATH）或嘗試 `command.exe`。以「不把 kiro-cli 錯建成 kiro-cli.cmd」為驗收；Cursor 的 `agent.cmd` 路徑不得回歸。

### 文件解鎖

比照 Cursor brain：說明如何設 `brain.agent: kiro`、需 `kiro-cli login`；Windows 可用 `kiro-cli`／`kiro-cli.exe`；記載待辦工具已更名為 `mytodo_*`。

## Implementation Contract

**行為：**

- `brain.agent` → enabled Kiro catalog entry 時可開大腦 session 並注入 telebrain（與可選 notion）MCP
- 權限 title `Running: @telebrain/project_list` 與 `Running: @telebrain/mytodo_list`（kind 空或 other）對白名單工具放行
- MCP surface 只暴露 `mytodo_*`，不再暴露 `todo_*`
- Claude／Cursor title 形態與 bypass 行為回歸不變（工具名改為 mytodo 後測試一併更新）
- Windows 設定 `command: kiro-cli` args `[acp]` 可 spawn
- README／example 不再寫「brain 不支援 kiro」

**介面：**

- `permission_titles(server, tool)` 回傳集合包含 Kiro 形態
- `Brain._gate`：title ∈ allowed ⇒ allow（不強制 kind）
- `_resolve_command`：修正 Windows `.cmd` 硬補
- `Tools.mytodo_add` / `mytodo_list` / `mytodo_complete` / `mytodo_cancel`（舊 `todo_*` 方法名移除）

**失敗模式：**

- 未知 title → 拒絕並 audit（不變）
- 呼叫舊名 `todo_list` 等 → MCP 無此工具（預期）

**驗收：**

- `tests/test_mcp_tools.py`／`tests/test_brain.py`：工具名與白名單用 `mytodo_*`
- `tests/test_brain.py`：Kiro 形態 title ± 空 kind 放行
- `tests/test_acp.py`：`kiro-cli` 解析與 `agent.cmd` 回歸
- `tests/test_config.py`：`brain.agent` 可指向 enabled kiro
- 文件人工檢視無「不支援 kiro brain」與舊 `todo_*` MCP 名作為現行工具
- （可選）spike：Kiro 對 `mytodo_list` 可呼叫成功

**範圍邊界：**

- 範圍內：titles、gate、Windows resolve、mytodo 改名、文件、測試、spike
- 範圍外：舊名 alias、Kiro extension UX、預設切換 brain agent

## Risks / Trade-offs

- [Risk] BREAKING：既有大腦對話／外部筆記仍寫舊工具名。→ Mitigation：一次切換；briefing 與文件用新名；無雙軌。
- [Risk] bare `mytodo_list` 若未來又被 CLI 內建搶名。→ Mitigation：前綴刻意避開常見 `todo_*`；必要時再改。
- [Risk] Kiro 更改 title 格式。→ Mitigation：helper 集中；spike 可重驗。
