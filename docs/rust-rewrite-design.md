# telebrain Rust 重寫 — 設計文件

> **歷史文件**：這份文件記錄已移除的 Rust 實作的設計與里程碑。目前的實作是 Go，架構見 [design/architecture.md](./design/architecture.md) 與 [design/go-structure.md](./design/go-structure.md)；以下的指令、路徑與模組名稱屬於當時的 Rust 專案，不再適用。

平行實作專案，跑在 git worktree `feat/rust`。目標不是完全 1:1 移植——多數行為（config.yaml 形狀、指令集語法、DB schema、權限模型）原樣保留，但 **agent backend 的 profile 差異（claude-code／cursor／kiro 的 ACP 協定差異）要重新設計成 trait 多型，不能在主流程裡用 if／match 依 profile 欄位分支**，這是這次重寫唯一刻意的行為/架構重設計點。

不進 Spectra／openspec——這是平行的實作專案，不是對現有 Python spec 的 delta change，用 delta spec 格式表達會非常肥腫。這份文件是重寫期間的持久參考。

## Spike 結論（已驗證，不是假設）

在 `spike/` 專案裡用 `cargo check` 實測過三個最大風險：

1. **teloxide 0.17（teloxide-core 0.13）的 Forum Topics 支援齊全**：`create_forum_topic`／`edit_forum_topic`／`close_forum_topic`／`delete_forum_topic`、`send_message` 等 payload 都有 `message_thread_id`，`ChatMember` 有 `can_manage_topics`。`/task` 跟 `preflight()` 需要的 API 一個不缺。
2. **官方 `agent-client-protocol` crate（v2.0.0）是一等公民**：文件明講「Clients that talk to ACP agents」就是 telebrain 的用法。`Client` role、session resume、permission request、MCP server refs 都原生支援，比 Python 的包裝更貼近協定本身。
3. **`rmcp`（v3.1.1）有 `transport-streamable-http-server` feature**，走 `tower::Service`，能掛進 axum，對應現在 `mcp/server.py` 用 uvicorn 跑的 streamable HTTP server。

三個套件加 tokio 一起 `cargo check` 乾淨編譯過，沒有版本衝突。結論：技術上可行，且 Rust 在 ACP 這塊的生態並不比 Python 弱。

## Goals

- 產出一個單一執行檔（`telebrain` bin），使用者不需要 Python/uv/venv 就能跑；`config.yaml` 格式與 Python 版相容（同一份 `config.example.yaml` 可以直接用）。
- 沿用現有 SQLite `schema.sql`，Rust 版跟 Python 版可以指向同一個 db 檔（不要求同時執行，但要求檔案格式相容，方便日後切換或並存測試）。
- 重新設計 agent profile 的差異處理，消除主流程裡依 profile 欄位分支的程式碼。
- 每個里程碑都要有可執行、可驗證的成果，並有對應單元測試；測試覆蓋寬度接近現有 Python 版（400+ 測試案例）的水準，不因為是重寫就放寬。

## Non-Goals

- 不重新設計 `config.yaml` 的欄位形狀、指令集語法（`/task`、`/agent`、`/project switch`、`/system` 等）、DB schema、`permissions.py` 的 `Action`/`Trigger`/`Decision` 真值表——這些原樣移植。
- 不追求跟 Python 版同時執行、互相熱切換；一次只有一個實作在跑同一個 db 檔。
- 不在這次重寫裡新增功能；現有 openspec 裡已 apply 的行為（`task-project-routing`、`task-agent-flag`、`session-system-prompt`、`switch-project`、`switch-agent`、`admin-only-commands`、`mention-gate` 等）原樣搬過來，不擴充範圍。
- 不處理 `notion_reporter.py` 對應的外部 Notion MCP 整合以外的新整合；照搬既有整合方式即可。

## Crate 佈局

單一 crate（`telebrain`），放在 `rust/` 子目錄（跟現有 Python 的 `src/telebrain` 並存，不互相覆蓋，方便重寫期間兩邊對照）；module 對應現有 Python package，不開 Cargo workspace：

```
rust/
  Cargo.toml
  src/
  main.rs           # __main__.py 對應：App 組裝、_route()
  config.rs         # config.py
  permissions.rs     # permissions.py
  commands.rs        # commands.py
  brain.rs            # brain.py
  scheduler.rs        # scheduler.py
  executor.rs          # executor.py（若證實仍有必要保留）
  projects.rs          # projects.py
  sessions.rs           # sessions.py（SessionRegistry/SessionSlot）
  chat/
    mod.rs               # chat/base.py：ChatAdapter trait、IncomingMessage
    telegram.rs           # chat/telegram.py
  agents/
    mod.rs                 # agents/base.py：AgentBackend trait
    acp.rs                  # agents/acp.py（改用 profile trait 多型）
    profile.rs               # agents/profiles.py 的 trait 化版本
    profiles/
      claude_code.rs
      cursor.rs
      kiro.rs
  db/
    mod.rs                    # db/store.py 對應：Store（sqlx）
    schema.sql                 # 原樣沿用
    userdata.rs                 # db/userdata.py
  mcp/
    mod.rs
    server.rs                    # mcp/server.py
    tools.rs                      # mcp/tools.py
    relay.rs                       # mcp/relay.py
```

## 依賴選擇

| 用途 | Crate | 備註 |
|---|---|---|
| async runtime | `tokio`（`full`） | |
| Telegram | `teloxide` 0.17（`macros`） | Forum Topics 已驗證齊全 |
| ACP client | `agent-client-protocol` 2.0 | 官方 SDK，`Client` role |
| Config | `serde` + `serde_yaml` | `#[serde(deny_unknown_fields)]` 對應 pydantic `extra="forbid"`；自訂 `Deserialize`／後處理驗證對應 `model_validator` |
| DB | `sqlx`（`sqlite`, `runtime-tokio`） | async native，對應現有 WAL + 兩個獨立 connection（telebrain 主程式／MCP server）同時寫的設計；需要 `DATABASE_URL` 或 offline query cache（`cargo sqlx prepare`）供 CI／無 db 檔時編譯 |
| Cron | `croner` 或 `cron` | 對應 `croniter` |
| 時區 | `chrono` + `chrono-tz` | 內建時區資料庫，Windows 上比 Python 的 `tzdata` 套件依賴更省心 |
| MCP server | `rmcp`（`server`, `transport-streamable-http-server`） | |
| HTTP server | `axum` | 搭配 `rmcp` 的 `tower::Service` |
| 錯誤處理 | `thiserror` + `anyhow`（bin 層） | |
| 測試 | `tokio::test` + `mockall`（或手寫 test double，比照現有 Python 測試用假 backend/chat adapter 的風格） | |

## Agent Profile Trait 重設計（本次唯一的架構重設計點）

### 現狀（Python，要消除的模式）

`agents/profiles.py` 的 `AgentProfile` 是純資料 dataclass（`auth_method_id`、`mode_ids`、`resume_kind`、`session_config_via`）；`agents/acp.py` 的 `_start()` 依這些欄位分支：

```python
if self._profile.auth_method_id:
    await conn.authenticate(method_id=self._profile.auth_method_id)
...
if resume:
    resume_call = getattr(conn, self._profile.resume_kind)  # 字串反射
    await resume_call(session_id=resume, cwd=cwd, mcp_servers=payload)
...
if self._profile.session_config_via == "rpc":
    if model: await _set_and_verify(conn, session_id, "model", model)
```

`_spawn_args()` 也依 `via == "cli"` 分支要不要把 `--model`/`--effort` 塞進 spawn 參數。

### Rust 設計：trait 多型，主流程零分支

```rust
#[async_trait]
pub trait AgentProfile: Send + Sync {
    fn name(&self) -> &'static str;

    /// spawn 子行程時的額外參數；CLI 傳 model/effort 的 profile（如 Kiro）在這裡塞。
    fn spawn_args(&self, base: &[String], model: Option<&str>, effort: Option<&str>) -> Vec<String>;

    /// initialize 完成後要不要 authenticate；預設 no-op（trait 預設方法，不是呼叫端判斷）。
    async fn authenticate(&self, conn: &AcpConnection) -> Result<()> { Ok(()) }

    fn mode_id(&self, mode: SessionMode) -> &'static str;

    /// 開新 session 或 resume；每個 profile 自己決定呼叫 `new_session`／`resume_session`／`load_session`
    /// 哪一個，呼叫端不必知道方法名稱。
    async fn start_session(
        &self,
        conn: &AcpConnection,
        resume: Option<&str>,
        cwd: &str,
        mcp_servers: Vec<McpServerPayload>,
    ) -> Result<String>;

    /// RPC 設定 model/effort；CLI-配置的 profile（Kiro）覆寫成 no-op，因為已經在 spawn_args 做掉。
    async fn apply_model_effort(
        &self,
        conn: &AcpConnection,
        session_id: &str,
        model: Option<&str>,
        effort: Option<&str>,
    ) -> Result<()> { Ok(()) }
}
```

`AcpBackend::start()`（`_start()` 的等價函式）只做多型呼叫，沒有任何依 profile 型別／欄位的 `if`／`match`：

```rust
async fn start(&self, opts: StartOptions<'_>) -> Result<AcpSession> {
    let conn = spawn_and_initialize(&self.command, &self.profile.spawn_args(&self.args, opts.model, opts.effort)).await?;
    self.profile.authenticate(&conn).await?;
    let session_id = self.profile.start_session(&conn, opts.resume, opts.cwd, mcp_payload(opts.mcp_servers)).await?;
    conn.set_session_mode(&session_id, self.profile.mode_id(opts.mode)).await?;
    self.profile.apply_model_effort(&conn, &session_id, opts.model, opts.effort).await?;
    Ok(AcpSession::new(conn, session_id, self.prompt_timeout))
}
```

`AcpBackend` 持有 `profile: Box<dyn AgentProfile>`（透過建構子注入，對應 config.yaml 的 `profile: "claude-code"|"cursor"|"kiro"` 字串）。**Profile 名稱到實例的查找維持 `HashMap<&str, fn() -> Box<dyn AgentProfile>>` 或等價的靜態表**（現有 Python 版的 `PROFILES: dict[str, AgentProfile]` 本來就是純查表、沒有分支，這點不變，只是查到的不再是資料 struct 而是 trait object）。

三個具體實作：

- `ClaudeCodeProfile`：`authenticate` 用預設 no-op；`start_session` 呼叫 `conn.new_session()` 或 `conn.resume_session()`；`apply_model_effort` 呼叫 RPC `set_config_option`（對應現有 `_set_and_verify`，這段驗證邏輯抽成共用 helper 函式，各 profile 的 `apply_model_effort` 自己選擇呼叫或不呼叫，不是被中央邏輯決定）。
- `CursorProfile`：`authenticate` 呼叫 `conn.authenticate(method_id="cursor_login")`；`start_session` 呼叫 `conn.load_session()`（不是 `resume_session()`）；`apply_model_effort` 同樣走 RPC。
- `KiroProfile`：`spawn_args` 在 `resume.is_none()` 時把 `--model`/`--effort` 塞進 base；`start_session` 呼叫 `conn.load_session()`；`apply_model_effort` 覆寫成 no-op（已經在 spawn 時做掉）。

### 驗收標準

- `AcpBackend` 的 `start()`／等價方法原始碼裡，搜尋不到任何 `match profile`／`if profile.name() == ...`／`if let Some(...) = profile.downcast::<...>()` 這類依 profile 具體型別分支的程式碼。
- 新增第四個 profile（測試用假 profile）不需要修改 `AcpBackend` 或 `start()` 本體，只需要新增一個 `impl AgentProfile` 並登記進查找表。
- 單元測試：三個具體 profile 各自的 `spawn_args`／`mode_id`／`start_session`（用 mock connection 斷言呼叫了正確的方法）／`apply_model_effort` 行為，對照現有 Python 版 `tests/test_acp.py`（若存在）或等價測試涵蓋的案例。

## 里程碑

每個里程碑都要能跑（不是只編譯過），並有對應單元測試。

### M0 — 專案骨架

- Cargo 專案初始化（把 `spike/` 的驗證結果收斂成正式 `Cargo.toml`）。
- `config.rs`：`serde` 反序列化 `config.yaml`，`deny_unknown_fields`，自訂驗證對應現有 `_check_brain_agent_exists` 等 `model_validator`。
- 基本錯誤型別（`thiserror`）、logging（`tracing`）。
- 驗收：能載入 `config.example.yaml`（填好必要欄位）成功，缺欄位／欄位錯誤能給出跟 Python 版同等資訊量的錯誤訊息。

### M1 — Telegram adapter

- `chat/telegram.rs`：teloxide 收發訊息、`ChatAllowlist`（chat/user/thread 白名單）、`strip_leading_mention`、`is_mentioned`、Forum Topics（`create_forum_topic`、`send_message` 帶 `message_thread_id`）、`preflight()` 的權限檢查。
- 驗收：能連上一個測試 bot，收到訊息、依白名單過濾、能開一個 forum topic 並在裡面發訊息。單元測試涵蓋 mention 剝除、白名單判斷、thread id 正規化（比照 `tests/test_telegram.py`、`tests/test_mention.py`）。

### M2 — ACP agent backend（含 profile trait 重設計）

- `agents/mod.rs`：`AgentBackend`／`AgentSession` trait。
- `agents/acp.rs` + `agents/profile.rs` + 三個具體 profile：如上一節設計。
- 驗收：對一個真的 agent CLI（如 claude-code）跑通「開 session → 送一輪 prompt → 收到回覆 → 關閉」，不透過 Telegram，純命令列或測試程式驗證。單元測試涵蓋 profile trait 的驗收標準（見上）。

### M3 — DB 層

- `db/mod.rs`：sqlx 版 `Store`，`schema.sql` 原樣沿用（跑 `cargo sqlx prepare` 或等價 offline cache）。
- `projects.rs`：對應 `projects.py` 的專案 CRUD（`add`／`set_writable`／`set_system_prompt`／`remove`／`listing`）。
- 驗收：能對同一份 `schema.sql` 建出的 db 檔做 sessions／projects 的讀寫，含 `upsert_session`、`get_session`、`find_project` 等；單元測試對照現有 `tests/test_sessions_store.py`、`tests/test_projects.py`。

### M4 — Brain + 指令集 + 權限（完整對話路通）

- `sessions.rs`：`SessionRegistry`／`SessionSlot`。
- `permissions.rs`：`Action`/`Trigger`/`Decision`/`decide()`，真值表原樣移植。
- `brain.rs`：`_ensure_slot`／`_gate_for`／`extract_task`／`run_in_thread`／`switch_agent`／`switch_project`／`set_system_prompt`／`reload_session` 等現有能力全部搬過來。
- `commands.rs`：`/task`、`/agent`、`/project`（含 `switch`）、`/system`、`/reset`、`/bypass`，admin_id 檢查、mention gate（依 M4-1 修正後的一致行為）。
- 串起 M1（Telegram）+ M2（agent backend）+ M3（DB），完整訊息路由跑通。
- 驗收：能用真的 Telegram bot、真的 agent CLI，跑一輪 `/task` 開 topic → 自動執行 → 回覆；跑 `/agent`／`/project switch`／`/system` 驗證重建 session 行為正確。單元測試覆蓋寬度對照 `tests/test_brain.py`、`tests/test_commands.py`、`tests/test_main.py`。

### M5 — Scheduler

- `scheduler.rs`：cron 解析（`croner`）、`decide()` 的 `Trigger::SCHEDULE` 分支、排程執行對應 backend。
- 驗收：能設一筆排程，等到 `next_run` 時間到自動觸發、寫回 `next_run`；單元測試對照 `tests/test_scheduler.py`。

### M6 — MCP server + 工具集

- `mcp/server.rs` + `mcp/tools.rs` + `mcp/relay.rs`：`rmcp` + axum 起 streamable HTTP server，暴露 `send_message`／`schedule_add`／todo 系列／`project_propose` 等既有工具，`relay.py` 的 reply-relay 機制。
- 驗收：agent CLI（透過 M2 的 backend）能呼叫這些 MCP 工具、成功寫回 DB／觸發 Telegram 送訊息；單元測試對照 `tests/test_mcp_tools.py`、`tests/test_reply_relay.py`。

### M7 — 單一執行檔打包與發布

- release profile 調校（`opt-level`、`lto`、`strip`）、跨平台編譯（至少 Windows，視需要加 Linux）。
- 安裝文件：單一執行檔 + `config.yaml` 的最小安裝步驟，取代現有 README 裡的 `uv sync` 流程。
- 驗收：產出的執行檔在乾淨環境（沒裝 Python/uv）能直接跑起來連上 Telegram。

## Risks / Trade-offs

- [`sqlx` 需要編譯時能連到（或有 offline cache 的）db 檔，CI／開發機沒有 db 檔時會編譯失敗] → M3 一開始就把 `cargo sqlx prepare` 產生的 `.sqlx/` cache 檔案 commit 進 repo，往後改 schema 或查詢時記得重新產生。
- [teloxide／`agent-client-protocol`／`rmcp` 都是相對年輕的 crate，版本可能還在快速迭代] → spike 已經鎖定目前能用的版本組合（teloxide 0.17、agent-client-protocol 2.0、rmcp 3.1.1），先在這個版本組合上完成 M0-M7，之後再考慮升級。
- [單一 crate 隨里程碑推進會愈來愈大] → 如果之後真的痛，可以在完成 M7 後視情況拆 workspace；現階段不預先拆，避免過度工程。
- [Kiro／Cursor 這類 CLI 型 agent 的實際協定細節，可能跟 Python 版的既有假設有落差（`_start()` 檔頭列的那幾條「實測得到的約束」）] → M2 完成時逐條核對 `agents/acp.py` 檔頭的既有約束（Windows 副檔名解析、`new_session` 預設 mode、權限回應格式、SDK 收尾例外），在 Rust 版對應處留同等級的註解記錄，不要假設協定文件寫的就是實際行為。

## Open Questions

- `executor.py` 現在已經接近空殼（只剩 bypass 旗標跟 registry 掛點，佇列式 `run_forever` 已移除）——M4 時要確認這個型別在 Rust 版是否還有存在必要，或者直接把 bypass 旗標併進 `Brain`／`App` 對應的結構裡。
- `notion_reporter.py` 對應的外部 Notion MCP 整合，在依賴清單裡還沒安排對應 crate（目前是用既有 `mcp` Python 套件當 client 呼叫外部 server）；M6 時要確認 `rmcp` 的 client 端 feature（`client`／`transport-streamable-http-client`）是否足以取代。
