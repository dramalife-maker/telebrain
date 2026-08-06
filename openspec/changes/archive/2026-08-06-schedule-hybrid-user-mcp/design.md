## Context

排程 `Scheduler._run_agent` 開 ACP session 時未傳 `mcp_servers`，worker 沒有 telebrain 工具（`mytodo_*`、`schedule_*` 等）。使用者目標是 hybrid：**不要阻止 agent 自載自家 user scope**，並**附加 telebrain 自己的 MCP**。

本機 spike（`scripts/spike_mcp_add_vs_replace.py`，Cursor `agent acp` 與 Claude `claude-agent-acp`）：

| Case | user MCP（如 notion-reporter／context7） | telebrain |
| --- | --- | --- |
| `mcp_servers=[]` | 仍可見（Cursor；Claude 可見其 user HTTP） | 不可見 |
| `mcp_servers=[telebrain]` | 仍可見 | 可見 |

結論：`mcp_servers` 在這兩條路徑上是 **merge／附加**，不是整包覆寫。因此 inject 清單應只有 telebrain，不必再解析使用者 mcp.json 去重塞 HTTP。

## Goals / Non-Goals

**Goals:**

- 排程 agent session 附加 telebrain 內建 MCP。
- 不阻止（也不依賴 telebrain 去重做）agent user-scope 自載。
- Scheduler 從 App 取得既有 MCP 連線資訊，不自己讀使用者設定檔。

**Non-Goals:**

- Profile 級「讀 ~/.cursor/mcp.json／~/.claude.json 全量 HTTP」resolver。
- Brain 掛載／白名單變更。
- stdio MCP 的 `McpServerRef` 注入。
- 以「空 `[]` 會清掉 user MCP」為前提的 ACP 大改造（spike 未重現該行為）。

## Decisions

### Decision: Strategy 固定 hybrid = 自載 + 只附加 telebrain

一律 hybrid，無 native／inject 模式開關。附加內容固定為 telebrain 本地 MCP（`McpServerRef` name／url／token 與 brain／MCP server 設定同源）。使用者自己的 MCP 留給各 agent 自載。

Alternatives considered:
- Inject 整包 user HTTP → 與「附加 telebrain」目標不符，且 spike 顯示無必要。
- 纯依赖自載、不傳 telebrain → 排程依舊沒有 mytodo／schedule 工具。

### Decision: 不實作 per-profile user MCP 檔案 resolver（本 change）

取消先前「Cursor／Claude 各自 resolve user HTTP 清單」的設計。Profile 差異仍只影響既有 ACP quirks（auth／mode／resume）；MCP 附加對排程是「一律加 telebrain」。

Alternatives considered:
- 保留 resolver interface 預留 → 目前無呼叫端需求，避免空架構。

### Decision: Spike 佐證 merge，當作實作前提

以 `scripts/spike_mcp_add_vs_replace.py` 結果為準：傳 `[telebrain]` 時 user-scope（含 Cursor stdio）仍在。若未來某 agent 版本改成覆寫語意，另開 change 處理。

### Decision: Scheduler 注入點與接線

`App` 建立 `Scheduler` 時傳入與 brain 相同的 telebrain `McpServerRef`（或 url／token／name 三件套）。`_run_agent` → `open_session(..., mcp_servers=[telebrain])`。`static` 排程不變。

### Decision: 測試以假 backend 參數斷言為準

不在 CI 重跑真實 Cursor／Claude spike。單元測試斷言 `open_session` 收到恰好一個 name 為 telebrain 的 server（url／token 符合注入值）。

## Implementation Contract

**Behavior**

- `kind=agent` 排程觸發開 session 時，`mcp_servers` 包含 telebrain 內建 MCP。
- telebrain 不解析、不重塞使用者 mcp.json 內容。
- 不阻擋 agent 自載 user-scope（本 change 透過「只附加 telebrain、採 merge」達成）。

**Interface / data shape**

- `Scheduler` 持有（或可取得）一個 `McpServerRef`：`name` 為 telebrain MCP server 名，`url`／`token` 為執行中 MCP 設定。
- `open_session(..., mcp_servers=[that_ref])`。

**Failure modes**

- MCP 未就緒導致工具呼叫失敗：沿用既有 agent／回報錯誤路徑；本 change 不新增啟動期硬依賴檢查（`new_session` 既有約束：URL 錯不一定讓開 session 失敗）。

**Acceptance criteria**

- 假 backend：agent 排程觸發後 `open_session` 的 `mcp_servers` 含 telebrain，且不含從使用者 mcp 檔捏造的額外 server。
- static 排程不呼叫 `open_session`。
- 既有排程測試不回歸。

**Scope**

- In: Scheduler／App 接線、測試、spec／design 對齊 spike。
- Out: user mcp resolver、Brain、stdio inject、ACP 省略空陣列特判。

## Risks / Trade-offs

- [未來 agent 把 mcp_servers 改成覆寫] → Mitigation：保留 spike 腳本可重跑；壞了再開 change。
- [排程 cwd／MCP approval 導致自載失敗] → Mitigation：非本 change 範圍；自載問題與「有無注入 telebrain」分開查。

## Migration Plan

- 部署：更新程式並確保 MCP server 與現行 brain 一樣在跑即可。
- Rollback：回復 Scheduler 不傳 `mcp_servers`。

## Open Questions

- （無阻擋）是否要在排程 cwd 與 MCP approval 上另開調查——與本 inject 無關。
