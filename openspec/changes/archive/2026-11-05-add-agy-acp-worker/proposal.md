## Why

telebrain 目前支援 Claude Code、Cursor、Kiro 與 Codex 等 ACP agent 作為 worker。使用者在開發工作流程中亦使用 Google Antigravity (`agy`)，希望能將 `agy` 作為可派工的 worker agent，讓 Telegram 任務與排程能交由 `agy` 執行。透過 ACP adapter（如 `antigravity-acp` / `agy-acp`），可以沿用現有 ACP 架構無縫接入。

## What Changes

- 在 `AgentProfileName` 中新增 `Agy` profile（字串標識為 `agy`），預設 command 為 `agy-acp`，預設 args 為 `[]`。
- 新增 `src/agents/profiles/agy.rs` 實作 `AgentProfile` trait：
  - `name()` 回傳 `"agy"`
  - `mode_id()` 與 `spawn_args()`：支援 Auto 模式與 Bypass 模式（Bypass 時注入 `--dangerously-skip-permissions`）
  - `resume_session()`：呼叫 `session/load` 或相容的 ACP resume 協定
  - `list_models()`：呼叫 `agy models` 解析輸出並回傳模型清單
  - `apply_model_effort()`：透過 ACP RPC `session/set_config_option` 設定 model 與 effort
- 擴充設定與資料庫管理：
  - 更新 `src/agents/resolve.rs` 與 `src/db/settings.rs` 支援 `agy` profile 轉換與持久化
  - 更新設定 API (`src/settings/handlers.rs`) 與設定頁面 (`src/settings/page.html`)，在 Agent 編輯與 Model Catalog 加入 `agy`
- 更新文件與範例設定檔（`README.md`、`config.example.yaml`）。

## Non-Goals (optional)

- 本次變更不將 `agy` 設為預設大腦（`brain.agent`），僅先開放作為 worker agent，比照 Cursor 與 Kiro 剛接入時的漸進驗證策略。
- 不在 telebrain 內重新實作一套非 ACP 的 stream-json 客戶端，直接透過標準 ACP adapter (`agy-acp`) 串接。

## Capabilities

### New Capabilities

- `agy-acp-worker`: Antigravity (`agy`) CLI 可被設定為啟用的 ACP worker，透過 ACP 開啟／接回 session、串流輸出、處理工具審批與執行任務。

### Modified Capabilities

- `profile-model-catalog`: 擴充支援 `agy` profile 的模型查詢，透過 `agy models` 解析可用模型並持久化到 `agent_models` 快取。

## Impact

- 影響程式碼：
  - 新增：`src/agents/profiles/agy.rs`
  - 修改：`src/config.rs`, `src/agents/profiles/mod.rs`, `src/agents/resolve.rs`, `src/db/settings.rs`, `src/settings/handlers.rs`, `src/settings/page.html`, `README.md`, `config.example.yaml`
- 依賴項：本機需安裝 `agy` 與 `antigravity-acp`（`npm i -g antigravity-acp`）。Rust 依賴不需變更。
