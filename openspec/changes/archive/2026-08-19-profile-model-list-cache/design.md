## Context

Agent／大腦的 `model` 是自由文字。各 profile 套用 model 的方式不同（Kiro spawn `--model`，Claude／Codex 走 session config）。桌面沒有合法 id 清單。Kiro／Cursor 有非互動 list；Claude Code 沒有（只有 session `/model`）；Codex 僅有 `codex debug models`。telebrain 已用 sqlite；`Store::connect` 會 `apply_schema`。設定模式可能沒有 store。

## Goals / Non-Goals

**Goals:**

- 每個 profile 能提供模型清單
- 清單快取在 sqlite，重開桌面可立刻下拉
- Claude 用 seeder 寫入目前常見 id
- 有 CLI 的 profile 刷新成功後覆寫該 profile 的 cli 快取
- 桌面模型欄可選清單，也可留空或手打

**Non-Goals:**

- 不驗證使用者手打的 id 是否在清單裡（仍允許）
- 不在本次做 effort 清單
- 不開 ACP session 只為撈 models
- 不把清單當 MCP 工具暴露給大腦
- 不刪 Telegram／YAML 裡既有的自由文字 model

## Decisions

### Profile 實作 list_models

`AgentProfile` 新增 `list_models(command) -> Result<Vec<ModelEntry>>`。`ModelEntry` 至少有 `id`（寫進 config 的值）與可選 `label`。

- kiro：`{command} chat --list-models --format json`，parse JSON
- cursor：`{command} --list-models`（或 `models`），parse 文字／JSON
- codex：嘗試 `codex debug models`；parse 失敗視為該次刷新失敗，不清快取
- claude-code：不 spawn CLI，回傳 seeder 同一份靜態清單（給測試與無 DB 路徑）；寫入仍以 sqlite seeder 為準

`command` 用該 profile 的預設 command（或呼叫端傳入的 catalog command）。快取 key 只有 `profile`，同一 profile 的多個具名 agent 共用清單。

### sqlite 表 agent_models

```
profile TEXT NOT NULL
model_id TEXT NOT NULL
label TEXT NOT NULL DEFAULT ''
source TEXT NOT NULL CHECK (source IN ('seed', 'cli'))
fetched_at TEXT NOT NULL DEFAULT (datetime('now'))
PRIMARY KEY (profile, model_id)
```

放進 `schema.sql`；`CREATE TABLE IF NOT EXISTS` 即可，既有庫第一次 connect 會建表。

### Seeder 在開庫時跑

`Store::connect` → `apply_schema` 之後呼叫 seeder。seeder **刪除並重建** 該 profile 所有 `source = 'seed'` 列，再插入程式內清單。不碰 `source = 'cli'` 列。升級 binary 後下次開庫，Claude 清單跟著程式走。

Claude seed（`model_id` 即 `--model`／config 可寫的值）：

- `haiku`, `sonnet`, `opus`, `fable`
- `claude-haiku-4-5`, `claude-sonnet-4-5`, `claude-sonnet-4-6`, `claude-sonnet-5`
- `claude-opus-4-6`, `claude-opus-4-7`, `claude-opus-4-8`, `claude-opus-5`
- `claude-fable-5`

label 可與 id 相同或短名（例如 haiku → Haiku）。其他沒有穩定 CLI 的 profile 本次不 seed。kiro／cursor／codex 第一次是空快取，直到 CLI 刷新成功。

### 刷新策略

`GET /api/models?profile=<name>`：讀 sqlite。若該 profile 零列且 `list_models` 會 spawn CLI，則嘗試刷新一次再讀。`GET /api/models?profile=<name>&refresh=1`：有 CLI 就強制刷新；claude-code 忽略 refresh（或只重跑 seeder）。刷新成功：刪該 profile 的 `source = 'cli'` 列，插入新列。刷新失敗：保留舊列，回應帶非空 `notice`，HTTP 仍 200。無 store：503。

桌面開 Agent／大腦時先 GET 無 refresh（立刻有 Claude seed／舊 cli 快取），再可背景 `refresh=1`。

### 桌面模型欄

Agent 列與大腦 `model` 改成 `<select>`（含空白「預設」）+ 若目前值不在清單則多一個 option 保留該值。仍允許儲存清單外的字串。不顯示 command／args。無 store 時退回文字框。

## Implementation Contract

**Behavior:** 開庫後 claude-code 快取已有 seeder 清單。桌面選 kiro 可看到上次 CLI 快取；refresh 成功則換成新清單。手打未知 id 仍能存進 YAML。

**Interface / data shape:**

- `AgentProfile::list_models(&self, command: &str) -> Result<Vec<ModelEntry>>`
- 表 `agent_models`
- `GET /api/models?profile=&refresh=` → `{ ok, profile, models: [{ id, label, source }], notice }`

**Failure modes:** CLI 不存在／非 0／parse 失敗 → 不清快取、`notice` 說明。未知 profile → 400。無 store → 503。

**Acceptance criteria:**

- connect 後 SELECT claude-code 含 `haiku` 與 `opus`
- seeder 再跑不複製列、會更新 seed 清單
- kiro list_models 測試可用假 CLI 輸出寫入 cli 列
- `PAGE_HTML` 模型欄對應 `/api/models`
- 無 store 的 GET 503

**In scope:** trait、四個 profile、schema／seeder、REST、設定頁下拉。

**Out of scope:** effort 清單、ACP session 撈 models、MCP 工具、強制 id 必須在清單。

## Risks / Trade-offs

- [Risk] Claude seed 過期 → seeder 跟版本走，升級後下次開庫重寫 seed 列
- [Risk] `codex debug models` 不穩 → 失敗保留快取；不因此擋儲存
- [Risk] CLI 刷新幾秒 → 先回快取，refresh 當明確／空快取時才打

## Migration Plan

新表，無舊資料。回退：還原程式，表留著無妨。

## Open Questions

（無）
