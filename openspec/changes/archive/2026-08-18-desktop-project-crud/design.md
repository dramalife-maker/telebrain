## Context

`projects` 表在 sqlite：name、path、aliases（JSON 陣列字串）、writable、description、enabled、system_prompt。人手寫入目前只有 Telegram `/project add|list|writable|system|remove`（`src/projects.rs`）。大腦 MCP 只能 `project_list`（enabled）與 `project_propose`（待確認，不直接 INSERT projects）。`commands.rs` 仍寫「writable 只能經由此路徑切換」——那是相對 MCP，不是相對桌面操作者。

桌面殼左欄目前四工具（狀態／日誌／記憶／設定）。記憶已用 loopback REST + `SettingsState.store`；設定模式 store 為 None 時 503。專案同樣不在 `config.yaml`，不該走設定的儲存／套用。

## Goals / Non-Goals

**Goals:**

- 桌面可列表（含停用）、新增、就地改、刪除專案目錄列
- 與 `/project` 共用同一張表與路徑檢查
- 設定模式顯示不可用，不假裝可寫

**Non-Goals:**

- 不在桌面做 `/project switch`（那是 session 綁定，不是目錄 CRUD）
- 不在桌面處理 `project_proposals`（大腦提議確認仍走聊天）
- 不新增 MCP 寫入工具
- 不拿掉 Telegram `/project` 指令
- 不引入檔案挑選器、Tauri IPC、前端框架
- 不改 `/task` 抽取邏輯（仍只看 enabled 列）

## Decisions

### 左欄第五工具「專案」

工具順序：狀態、日誌、記憶、專案、設定。`?view=project` 可直達。儲存／套用仍只在設定工具。專案列的改動立即打 REST，不進 `PUT /settings/api/config`。

### REST 掛 settings router

同源 loopback：

- `GET /api/projects` → `{ ok, projects: [{ id, name, path, aliases, writable, enabled, description, system_prompt }] }`
- `POST /api/projects` → `{ name, path, writable?, enabled?, description?, aliases?, system_prompt? }`；成功 `{ ok, id }`
- `PUT /api/projects/{id}` → 同上欄位（全量）；成功 `{ ok: true }`
- `DELETE /api/projects/{id}` → `{ ok: true }` 或 404

`aliases` 在 JSON 是字串陣列，不是 DB 裡的 `'[]'` 文字。`system_prompt` 缺省或空字串寫成 NULL。無 store：503。驗證失敗：400。名稱衝突：400。路徑不是存在的目錄：400。未知 id：404。

### 寫入走 projects 模組

Handlers 用 `state.store.pool()` 呼叫 `projects` 模組，不另開一套 SQL。現有 `add`／`set_writable`／`set_system_prompt`／`remove` 不夠就在同模組補 `list_all`（含停用與 aliases／enabled／system_prompt）與 `update`（依 id；可改 name／path／writable／enabled／description／aliases／system_prompt）。`add` 與 `update` 的 path 都走 `resolve_path`。新增預設 writable=false、enabled=true。刪除語意與 `/project remove` 相同（`schedules.project_id` ON DELETE SET NULL）。

否決：把 CRUD 塞進 `UserDataStore`——slash 已經用 `projects.rs`，兩套寫入會分叉。

### 列表含停用列

桌面是管理員視角，列出全部列。MCP `project_list` 與 `/task` 抽取仍只看 `enabled = 1`。

### writable 桌面可改

操作者在桌面勾選可寫，等同 `/project writable on|off`。MCP 與 `project_propose` 仍不能設 writable。更新 `commands.rs` 註解：writable 由人手路徑（slash 或桌面）切換，不是大腦工具。

### 不含提議與 session switch

待確認提議不出現在專案工具。切換目前 chat 的專案綁定仍用 `/project switch`。

## Implementation Contract

**Behavior:** 完整 runtime 開專案工具可見全部目錄列，可新增／改欄位／刪除；路徑必須是已存在目錄。設定模式顯示不可用，API 503。改完後 `/project list` 與大腦 `project_list`（僅 enabled）看到同一張表。

**Interface / data shape:** 上述 REST；`projects::{list_all, add, update, remove}`（名稱以實作為準）。aliases JSON 陣列。

**Failure modes:** 空名稱、目錄不存在、名稱衝突 → 400 且表不變。未知 id → 404。無 store → 503。刪除後相關排程 `project_id` 變 NULL，下次觸發沿用既有停用行為。

**Acceptance criteria:**

- `projects` 測試：list_all 含停用；add 目錄不存在失敗；update 改 path／writable／enabled；remove 後 list 沒有該列
- HTTP 測試：CRUD round-trip；無 store 503
- `PAGE_HTML` 含「專案」、`data-tool="project"`、`/api/projects`、`?view=project`；工具順序狀態／日誌／記憶／專案／設定
- 專案工具可見時不顯示儲存／套用

**In scope:** 左欄工具、REST、`projects` 列表／更新、slash 註解。

**Out of scope:** 提議確認 UI、session switch、MCP 寫入、檔案挑選器。

## Risks / Trade-offs

- [Risk] 改 name 後 `/task` 抽取對不到舊名稱 → aliases 可填舊名；不自動遷移
- [Risk] 桌面把 writable 打開比 slash 更順手 → 這是目標；MCP 仍不能寫
- [Risk] 刪除仍有 session 綁該 project_id → 沿用既有 resume 找不到專案時退回大腦 cwd，不在本次改

## Migration Plan

無資料遷移。回退：還原程式，表資料保留，slash 仍可用。

## Open Questions

（無）
