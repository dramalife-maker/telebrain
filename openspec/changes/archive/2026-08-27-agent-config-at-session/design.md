## Context

`App::build` 開機時把 `Config.agents` 複製進 `Brain.catalog`／`Scheduler.agents`，並用 `build_backends` 依當下 profile／command 建死 `HashMap<String, Arc<dyn AgentBackend>>`。`Brain::resolve_agent` 只從這份快取取 backend 與 model／effort。因此操作員改 `agents` 表（例如 `crm-devops` 的 profile 從 kiro 改 cursor、model 改 NULL）後，未 apply-and-restart 時新開 session 仍 spawn 舊 CLI。

設定頁「套用並重啟」已能全量重建；本 change 要的是 **不必重啟**，在開／重建 ACP session 當下以 SQLite 為準。

## Goals / Non-Goals

**Goals:**

- 聊天與排程在開／重建 ACP session 時從 `agents` 表讀取該列，組出 backend（含 profile／command／args）與 model／effort
- 既有 live slot 不中途換 agent；強制重建（`/reset`、`/agent`、TTL、無 live slot）才吃新列
- 手改 SQLite 與設定頁存檔（未 apply）對「下次開 session」行為一致

**Non-Goals:**

- chat／MCP／brain／allowlist 等非 agents 設定的熱更新（仍靠 apply-and-restart）
- 進行中 `prompt` 不中斷切換 agent
- MCP tools／大腦 briefing 裡的 agent **名單文案**熱更新（可繼續用開機快取；真 spawn 以 DB 為準）
- 新增獨立 `/reload-agents` 指令或檔案 watch
- 改 settings UI 文案／按鈕（「套用並重啟」仍保留給非 agents 變更）

## Decisions

### Decision: 建 session 時從 DB 讀列，不做記憶體 catalog 熱更新

開／重建 session 當下 `SELECT`（或既有 `fetch_agents` 的單列查詢）讀 `agents`，不引入 `ArcSwap`／定期 reload。理由：與討論結論 C 一致，且手改 DB 無需額外觸發器。

Alternatives: 設定 API save 後更新記憶體 catalog；file／DB watch。否決：多一層同步狀態，且仍要解決 backend 重建問題。

### Decision: 依 DB 列動態組 AcpBackend，廢除「開機 backends map 當唯一真相」於 session 路徑

profile／command 變更時，只換 model 不夠。session 路徑改為：讀列 → `get_profile` → `AcpBackend::new(effective_command, effective_args, profile)` → `open_session`／`resume_session`。開機 `build_backends` 可保留給 `Brain::start` 探測或暫時相容，但 **ensure_slot／scheduler.run_agent／switch_agent 重建不得只查開機 map**。

Alternatives: 開機 map + 偵測列變更時 patch 單一 entry。否決：仍要熱更新機制，複雜度接近 catalog 熱更新。

### Decision: enabled=0 或列不存在時拒絕開新 session

解析時若名稱無列或 `enabled=0`，SHALL 失敗並回覆／記錄可理解錯誤，不得 fallback 到大腦預設 agent（避免「以為開了 crm-devops 其實開了 brain」）。`/agent` 用法列表可繼續用開機 enabled 名單（Non-Goal）；但實際切換成功路徑必須以 DB 再驗證。

### Decision: 排程與聊天共用同一解析函式

`Scheduler::run_agent` 每次 `open_session` 也走同一「依名稱從 DB 組 backend + model／effort」；排程列上的 `agent_model` 覆寫規則維持現狀（列上有 model 則覆寫 catalog／DB model）。

### Decision: TDD — 先測「改 DB 後再開 session」再改 production

專案 `tdd: true`。先寫（或擴充）測試：記憶體 catalog／backends 仍是舊 kiro，DB 已改成 cursor + model NULL，觸發開新 session 時 spawn 參數／解析結果為 cursor 預設 command，且 model 為 None。再實作解析與接線。

## Implementation Contract

**Behavior**

- 操作員更新 `agents` 某列後，不呼叫 apply、不重啟 process：下一次為該 agent **新建或強制重建** ACP session 時，使用該列當下的 profile／command／args／model／effort。
- 已持有 live slot 且未 force_new／未過期的 thread：繼續用既有 ACP process，不因 DB 變更而自動重建。
- 排程 agent 觸發每次新開 session，同樣讀 DB。

**Interface / data shape**

- 新增可測的解析 API（名稱可調整，行為固定），大致為：輸入 `pool` + agent name → 輸出 `AgentConfig`（或錯誤：missing／disabled）並能由此得到 `effective_command`／`effective_args`／`profile`／`model`／`effort`。
- `Brain::ensure_slot`（含 resume 失敗改開新、force_new）與 `Scheduler::run_agent` 在開 session 前呼叫該解析，不以開機 `catalog`／`backends` 作為 profile／command 來源。

**Failure modes**

- 列不存在或 disabled：開 session 失敗；聊天路徑回覆錯誤字串；排程路徑記錯誤並依既有排程失敗處理，不得靜默改用其他 agent。
- DB 讀取錯誤：同上，表面化錯誤。

**Acceptance criteria**

- 單元／整合測試：DB 列與開機快取不一致時，新 session 解析結果以 DB 為準（含 profile 變更與 model NULL）。
- 手動：改 `crm-devops` profile／model 後不重啟，`/reset` 或新 topic 後 log 出現對應 cursor／`agent` spawn，而非舊 `kiro-cli`。

**Scope boundaries**

- In：agents 列 → session open／rebuild；聊天 + 排程。
- Out：其他設定熱更新；live prompt 中途切換；briefing／MCP agent 名單熱更新；UI apply 按鈕語意改寫。

## Risks / Trade-offs

- [Risk] 每次開 session 多一次 SQLite 讀 → Mitigation：單列查詢成本可忽略；必要時可後續加短 TTL 快取（本 change 不做）。
- [Risk] `/agent` 用法列表與 DB 短暫不一致 → Mitigation：列為 Non-Goal；切換成功路徑仍以 DB 驗證。
- [Risk] resume 路徑帶入開機當下的舊 model 選項 → Mitigation：resume／open 的 `OpenSessionOptions.model`／`effort` 與 backend 皆來自當次 DB 解析。

## Migration Plan

- 無需 schema migration。部署即行為變更：改 agents 表後下次開 session 生效。
- Rollback：回復程式碼後恢復「僅開機／apply 載入」語意。

## Open Questions

- （無）討論已定 C；排程共用已同意。
