## Context

telebrain 目前透過 ACP (Agent Client Protocol) 支援 Claude Code、Cursor、Kiro 與 Codex。為擴展多 agent 生態，需支援 Google Antigravity (`agy`)。
`agy` CLI v1.5.0 原生未提供 `acp` 子指令，但社群與生態採用 `antigravity-acp` (指令為 `agy-acp`) 作為標準 ACP stdio adapter 來驅動 `agy`。藉由實作 `AgyProfile`，telebrain 可無縫將 `agy` 納入現有 ACP backend。

## Goals / Non-Goals

**Goals:**
- 在 telebrain 中加入 `agy` 作為 ACP worker agent profile。
- 設定省略 `command` 與 `args` 時，預設使用 `agy-acp` 與空參數。
- 支援 `Bypass` 模式注入 `--dangerously-skip-permissions`。
- 支援透過 `agy models` 動態解析與快取可用模型列表。
- 在 Web 設定介面與設定 API 中完整提供 `agy` profile 選項與模型刷新卡片。

**Non-Goals:**
- 不將 `agy` 設為預設大腦（`brain.agent`）；本階段先專注於 worker 角色。
- 不在 telebrain 內部實作直接解析 `stream-json` 的非 ACP backend。

## Decisions

### ACP Adapter Command and Defaults for Antigravity

- **Choice**: 將 `AgentProfileName::Agy` 的預設指令設為 `agy-acp`，預設參數設為空陣列 `[]`。
- **Rationale**: `agy-acp`（來自 `antigravity-acp` npm 套件）能以標準 ACP JSON-RPC over stdio 與 telebrain 通訊，使既有 `AcpBackend`、Windows `acp_shim`、串流與權限回呼完全通用。
- **Alternative considered**: 直接以子行程呼叫 `agy --input-format stream-json --output-format stream-json`。這需要重新開發整套 backend 與 session 狀態機，違反現有單一 ACP 架構原則。

### Session Mode Mapping and Bypass Permission Flags

- **Choice**:
  - `mode_id(SessionMode::Auto)` 與 `mode_id(SessionMode::Bypass)` 回傳 `SessionModeId::new("agent")`（或相容 ACP mode id）。
  - 在 `spawn_args` 中，若 mode 為 `SessionMode::Bypass`，則注入 `--dangerously-skip-permissions` 旗標；若為 `Auto` 則不注入。
- **Rationale**: 對齊 `agy` CLI 原生的權限跳過參數，確保在 Bypass 模式下自動執行工具而不受中斷阻擋。

### Model Discovery and Effort Configuration

- **Choice**:
  - `list_models` 執行 `agy models`，解析各行 Tab 分隔字串 (`<id>\t<label>`)，生成 `Vec<ModelEntry>`。
  - `apply_model_effort` 透過標準 ACP `SetSessionConfigOptionRequest` 傳送 `model` 與 `effort`（值為 `low`, `medium`, `high`, `xhigh`, `max`）。
- **Rationale**: `agy models` 是本機查詢已安裝模型的最即時可靠方式，格式固定且易於解析。

### Settings API and Control Panel Integration

- **Choice**:
  - 在 `src/settings/handlers.rs` 的 `KNOWN_PROFILES` 加入 `"agy"`。
  - 在 `src/settings/page.html` 的 Agent Profile 下拉選單加入 `agy` 選項，並在 Model Catalog 區塊加入 `agy` 刷新卡片。
- **Rationale**: 讓操作者在桌面應用程式與瀏覽器設定面板中能直覺管理、切換與刷新 `agy` 模型。

## Implementation Contract

- **Observable Behavior**:
  - 設定檔中可配置 `profile: agy` 的 agent；
  - 任務或排程指派給該 agent 時，telebrain 啟動 `agy-acp` 並能正常執行與串流回報；
  - `GET /api/models?profile=agy&refresh=1` 會執行 `agy models` 並回傳最新模型列表。
- **Interface & Data Shape**:
  - `AgentProfileName::Agy` 序列化字串為 `"agy"`；
  - `default_command()` 為 `"agy-acp"`，`default_args()` 為空陣列；
  - `AgyProfile` 實作於 `src/agents/profiles/agy.rs`。
- **Failure Modes**:
  - 若系統未安裝 `agy-acp`，啟動 session 時回報找不到執行檔或連線關閉，不崩潰主行程；
  - 若 `agy models` 執行失敗，保留既有資料庫快取並回報錯誤 notice。
- **Acceptance Criteria**:
  - 單元測試驗證 `AgyProfile` 的 mode id、spawn_args、以及 `parse_agy_models` 解析輸出；
  - 設定模組測試驗證 `agy` profile 的序列化、反序列化與 API 端點回應；
  - `cargo test --lib` 與 `cargo clippy --lib -- -D warnings` 通過。
- **Scope Boundaries**:
  - 僅變更 agent profile、設定解析與 Web UI；不變更 Telegram 核心調度邏輯與大腦 prompt。

## Risks / Trade-offs

- [使用者未全域安裝 `antigravity-acp`] → 在 README 與錯誤提示中明確說明前置條件 `npm i -g antigravity-acp`，並允許在設定中手動指定自訂 command 路徑。
