## Context

Cursor ACP 已透過 `AgentProfile` 支援 worker（auth=`cursor_login`、ASK→`agent` mode、`load_session` resume、blocking extension 自動拒絕）。大腦目前注入 HTTP MCP（`McpServerRef` → `_mcp_payload`）並以 `ask.title in _allowed_titles` 放行；白名單只含 Claude Code 慣用的 `mcp__telebrain__<tool>`。

本機 spike（`scripts/spike_cursor_brain.py`）結果：
- Cursor 能 authenticate、開空 cwd session、注入 telebrain MCP
- 模型能列出全部 telebrain 工具並發起 `todo_list`
- permission title 為 `telebrain-todo_list: todo_list`，不在舊白名單 → 被拒
- 將 Cursor 形 title 加入白名單後，`todo_list(status=open)` 成功回傳「沒有符合的待辦」

## Goals / Non-Goals

**Goals:**

- 操作者可把 `brain.agent` 設成啟用中的 Cursor catalog key，大腦行為與 Claude Code 大腦對齊：MCP 工具可用、權限閘道、`/reload`、session 逾時重建
- Brain 白名單同時承認 Claude Code 與 Cursor 的 MCP tool title 形態（含可選 notion-reporter）
- 文件明示 Cursor 可當 brain，並保留 blocking extension 自動拒絕說明

**Non-Goals:**

- 不實作 Cursor blocking extension（`cursor/ask_question` / `cursor/create_plan`）轉發到 Telegram
- 不改 ACP transport / `_mcp_payload` HTTP 形狀（spike 已證明 Cursor 吃得下現有 payload）
- 不把 Kiro 納入 brain（另案）
- 不修正 Windows 上 session 關閉後的 asyncio subprocess `__del__` 噪音（spike 觀察到但不影響功能）
- 不強制預設 `brain.agent` 改成 cursor（預設仍可維持 claude-code）

## Decisions

### Brain 權限白名單以「工具身分」比對，而非單一字串格式

Claude Code 回報 `mcp__telebrain__todo_list`；Cursor 回報 `telebrain-todo_list: todo_list`。在 `_allowed_titles`（或等價 helper）為每個允許的 `(server, tool)` 產生兩種以上的合法 title，gate 仍只看 `kind == "other"` + title 落在集合內。不解析任意字串當 shell。

替代方案「在 acp 層把 Cursor title 正規化成 Claude 格式」會把 vendor 差異藏進通用層，且可能影響 worker audit 顯示，故不採用。

### 文件解鎖，設定層不另加 guard

Config 本來就允許 `brain.agent` 指向任何 enabled catalog key。本 change 只更新 README / `config.example.yaml` 與 spec，不新增「禁止非 claude-code」的 validator（避免用程式硬鎖將來其他 profile）。

### Spike 腳本可保留供回歸，但不強制進 CI

真實 Cursor CLI + MCP 依賴本機登入與訂閱，單元測試用固定 title 字串覆蓋白名單邏輯；可選保留 `scripts/spike_cursor_brain.py` 給人工回歸。

## Implementation Contract

**行為：**

- `brain.agent` 指向 `profile: cursor` 且 enabled 的 catalog entry 時，App 啟動能建立大腦 session（含 auth），並注入既有 telebrain（與可選 notion）MCP
- 大腦收到 MCP 工具權限徵詢時，title 不論是 `mcp__telebrain__todo_list` 或 `telebrain-todo_list: todo_list`（tool=`todo_list`）皆應放行；未知 title 仍拒絕
- 非 `other` kind 的行為不變（仍受 bypass 旗標約束）
- README / example 不再寫「brain 不支援 cursor」

**介面：**

- 新增或擴充用來產生允許 title 集合的 helper（建議掛在 `mcp/tools` 或 `brain` 模組）：輸入 server 名稱 + tool 名稱，輸出 frozenset/set of titles，至少包含 Claude 與 Cursor 兩種形態
- `_allowed_titles` / brain `_gate` 改用該 helper；notion 工具同樣套用

**失敗模式：**

- 未知 MCP title → 拒絕並寫既有 audit／log（不變）
- Cursor CLI 未登入 → 既有 authenticate 失敗路徑上抛，啟動大腦失敗（不變）

**驗收：**

- `tests/test_brain.py`：固定 Cursor 形態 title 對白名單工具應 `True`、未知 title 應 `False`；Claude 形態回歸仍過
- 文件人工檢視：README / `config.example.yaml` 含 Cursor 當 brain 的說明，且無「本階段不支援 brain=cursor」措辭
- （可選手動）`scripts/spike_cursor_brain.py` 在 MCP 已啟動時 RESULT PASS 且工具回傳非「被拒絕」

**範圍邊界：**

- 範圍內：title 白名單、文件、brain 相關測試、可選 spike 腳本整理
- 範圍外：blocking extension UX、Kiro brain、ACP MCP payload 格式重做、預設切換 brain agent

## Risks / Trade-offs

- [Risk] Cursor 未來改 title 格式 → 白名單又對不上。→ Mitigation：helper 集中產生格式；失敗時 log 完整 title 方便更新；spike 腳本可快速重驗。
- [Risk] 過度寬鬆的 title 比對放行非 MCP 工具。→ Mitigation：僅為已知 `(server, tool)` 列舉精確字串，不做 substring / regex。
- [Risk] Cursor blocking extension 仍自動拒，操作體驗與 IDE 內 Cursor 不同。→ Mitigation：文件明示；另案處理。
