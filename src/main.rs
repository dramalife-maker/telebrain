//! 接線。
//!
//! 啟動順序：載設定 → 起 MCP server（背景 task）→ 等它就緒 → 起聊天 →
//! 起大腦／排程器 → 收訊息並路由。
//!
//! Python 版把 MCP server 開成獨立子行程，主要是因為 MCP SDK 的工具函式是
//! 同步的；`rmcp` 原生 async，這裡直接讓它在同一個 tokio runtime 裡當一個
//! 背景 task 跑（見 `mcp/server.rs` 開頭的說明），不用管子行程收尾，也不需要
//! Python 版 `_wait_for_mcp` 那種連 URL 路徑／認證錯誤都要分開驗證的邏輯——
//! client 端（Brain/Scheduler）跟 server 端在這裡是同一份 `Config` 建出來的，
//! 不會有跨行程設定漂移的風險，只需確認 port 真的開始接受連線。
//!
//! `self_repo`（Python 版用來擋「agent 改到 telebrain 自己原始碼」的比對基準）
//! 在 Python 版是靠原始碼 checkout 裡的 `pyproject.toml` 定位；Rust 版打包
//! 成單一執行檔後沒有這種原始碼樹可比對，目前退回目前工作目錄——這個防護
//! 只在「排程剛好指向跟 telebrain 執行目錄相同的路徑」時才會生效。

use std::collections::HashMap;
use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use std::time::Duration;

use telebrain::agents::acp::AcpBackend;
use telebrain::agents::base::{AgentBackend, McpServerRef};
use telebrain::agents::profiles::get_profile;
use telebrain::brain::{Brain, BrainOptions};
use telebrain::chat::telegram::{run_dispatcher, TelegramAdapter};
use telebrain::chat::{ChatAdapter, IncomingMessage, MessageFormat};
use telebrain::commands::{self, Take, TaskCommand};
use telebrain::config::{AgentProfileName, Config};
use telebrain::db::store::Store;
use telebrain::db::userdata::UserDataStore;
use telebrain::mcp::relay::ReplyRelay;
use telebrain::mcp::tools::{Tools, MCP_SERVER_NAME};
use telebrain::scheduler::{Scheduler, SchedulerOptions};
use telebrain::sessions::SessionRegistry;

fn profile_name(profile: AgentProfileName) -> &'static str {
    match profile {
        AgentProfileName::ClaudeCode => "claude-code",
        AgentProfileName::Cursor => "cursor",
        AgentProfileName::Kiro => "kiro",
        AgentProfileName::Codex => "codex",
    }
}

fn build_backends(config: &Config) -> anyhow::Result<HashMap<String, Arc<dyn AgentBackend>>> {
    let mut backends: HashMap<String, Arc<dyn AgentBackend>> = HashMap::new();
    for (name, agent) in config.enabled_agents() {
        let profile = get_profile(profile_name(agent.profile))?;
        let backend = AcpBackend::new(agent.command.clone(), agent.args.clone(), profile);
        backends.insert(name.to_string(), Arc::new(backend));
    }
    Ok(backends)
}

/// 等 MCP server 開始接受連線；純粹確認 port 有沒有活起來，不驗證路徑／認證
/// （client 端跟 server 端在這裡是同一份 Config 建出來的，沒有跨行程設定
/// 漂移的風險，不需要 Python 版 `_wait_for_mcp` 那種更重的檢查）。
async fn wait_for_mcp_port(host: &str, port: u16) -> anyhow::Result<()> {
    let deadline = tokio::time::Instant::now() + Duration::from_secs(30);
    loop {
        if tokio::net::TcpStream::connect((host, port)).await.is_ok() {
            return Ok(());
        }
        if tokio::time::Instant::now() >= deadline {
            anyhow::bail!("MCP server 在 30 秒內沒有開始接受連線（{host}:{port}）");
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
}

/// 大腦的 cwd：空目錄，不得指向任何 repo。
fn brain_workdir(database: &std::path::Path) -> anyhow::Result<String> {
    let dir = database
        .canonicalize()
        .unwrap_or_else(|_| database.to_path_buf())
        .parent()
        .map(|p| p.join(".brain"))
        .ok_or_else(|| anyhow::anyhow!("database 路徑沒有上層目錄：{}", database.display()))?;
    std::fs::create_dir_all(&dir)?;
    Ok(dir.to_string_lossy().to_string())
}

struct App {
    config: Config,
    chat: Arc<TelegramAdapter>,
    store: Arc<Store>,
    brain: Arc<Brain>,
    scheduler: Arc<Scheduler>,
    bypass: Arc<AtomicBool>,
    backends: HashMap<String, Arc<dyn AgentBackend>>,
    mcp_router: axum::Router,
}

impl App {
    async fn build(config: Config) -> anyhow::Result<Self> {
        let store = Arc::new(Store::connect(&config.database).await?);
        let chat = TelegramAdapter::new(
            &config.chat.token,
            config
                .chat
                .allowed
                .iter()
                .map(|(id, access)| (*id, access.user_ids.clone()))
                .collect(),
            config
                .chat
                .allowed
                .iter()
                .filter_map(|(id, access)| {
                    access
                        .thread_ids
                        .as_ref()
                        .map(|ids| (*id, ids.iter().map(|t| t.map(|v| v as i32)).collect()))
                })
                .collect(),
        );

        let backends = build_backends(&config)?;
        let brain_agent = config.brain.agent.clone();
        let brain_backend = backends
            .get(&brain_agent)
            .ok_or_else(|| anyhow::anyhow!("brain.agent {brain_agent:?} 沒有對應的 backend"))?
            .clone();
        let workdir = brain_workdir(&config.database)?;
        let bypass = Arc::new(AtomicBool::new(config.permissions.bypass_default));
        let bypass_for_brain = bypass.clone();

        let mcp_ref = McpServerRef {
            name: MCP_SERVER_NAME.to_string(),
            url: config.mcp.url(),
            token: config.mcp.token.clone(),
        };

        let userdata = Arc::new(UserDataStore::new(store.pool().clone()));
        let relay = Arc::new(ReplyRelay::new());
        let registry = Arc::new(SessionRegistry::new());
        let self_repo = std::env::current_dir().unwrap_or_else(|_| PathBuf::from("."));
        let scheduler = Arc::new(Scheduler::new(SchedulerOptions {
            store: store.clone(),
            chat: chat.clone(),
            config: config.scheduler.clone(),
            mcp: mcp_ref.clone(),
            backends: backends.clone(),
            agents: config.agents.clone(),
            self_repo,
        }));
        let tools = Tools::new(
            userdata,
            config.enabled_agents().keys().map(|s| s.to_string()).collect(),
            config.scheduler.timezone.clone(),
            relay.clone(),
            Some(registry.clone()),
            config.chat.group_id,
            config.chat.home_thread_id,
            Some(scheduler.clone()),
        );
        let mcp_router = telebrain::mcp::server::build_router(tools, relay, &config.mcp.token);

        let brain = Arc::new(Brain::new(BrainOptions {
            backend: brain_backend,
            chat: chat.clone(),
            store: store.clone(),
            config: config.brain.clone(),
            group_id: config.chat.group_id,
            home_thread_id: config.chat.home_thread_id,
            mcp: Some(mcp_ref),
            workdir,
            agent_catalog: config.agents.clone(),
            bypass_source: Arc::new(move || bypass_for_brain.load(Ordering::Relaxed)),
            registry,
            agent_name: brain_agent,
            backends: backends.clone(),
        }));

        Ok(Self { config, chat, store, brain, scheduler, bypass, backends, mcp_router })
    }

    async fn run(&self) -> anyhow::Result<()> {
        let mcp_handle = tokio::spawn(telebrain::mcp::server::serve(
            self.mcp_router.clone(),
            self.config.mcp.host.clone(),
            self.config.mcp.port,
        ));
        wait_for_mcp_port(&self.config.mcp.host, self.config.mcp.port).await?;
        tracing::info!(url = %self.config.mcp.url(), "MCP server 就緒");

        self.chat.start().await?;
        let group_id = self.config.chat.group_id.to_string();
        self.chat.preflight(&group_id).await?;

        if self.config.permissions.bypass_default {
            tracing::warn!("⚠️ bypass 模式由 config.yaml 開機啟用；權限詢問全部自動放行");
        }

        self.brain.start().await?;
        tracing::info!("大腦就緒");

        let mut dispatcher = tokio::spawn(run_dispatcher(self.chat.clone()));
        let scheduler_handle = tokio::spawn({
            let scheduler = self.scheduler.clone();
            async move { scheduler.run_forever().await }
        });

        let (hello_chat, hello_thread) = self.config.chat.hello_destination();
        self.chat
            .send(
                &hello_chat,
                &hello(&self.config),
                hello_thread.as_deref(),
                None,
                MessageFormat::Plain,
            )
            .await?;

        let mut stream = self.chat.listen();
        use futures::StreamExt;
        // 建在迴圈外面、用 &mut 借給 select! ——同一個 subscription 整個迴圈
        // 期間都活著。寫成 `_ = tokio::signal::ctrl_c() => {...}`（每輪迴圈
        // 都重新呼叫）會在每次 select! 重新進入時建一個新 future：贏家分支
        // 執行完那一刻，其餘分支（含這個）連同它底下的 OS handler 訂閱一起被
        // drop；只要 Windows 剛好在兩次進入 select! 之間（例如 route() 還在
        // await）送 CTRL_C_EVENT，tokio 的 handler 因為找不到活著的訂閱者，
        // 會回報「沒處理」，讓 Windows 直接用預設動作把整個 process 砍掉
        // （STATUS_CONTROL_C_EXIT），完全跳過下面的收工邏輯。
        let mut ctrl_c = std::pin::pin!(tokio::signal::ctrl_c());
        loop {
            tokio::select! {
                // dispatcher 一死就沒人取 updates，但 inbox_tx 還活著、stream 永遠
                // 不會結束——不在這裡收，整個 process 會靜默裝死。
                res = &mut dispatcher => {
                    tracing::error!(?res, "Telegram dispatcher 已結束，收工");
                    break;
                }
                maybe_msg = stream.next() => {
                    let Some(msg) = maybe_msg else { break };
                    if let Err(err) = self.route(&msg).await {
                        tracing::error!(chat_id = %msg.conversation_id, ?err, "處理訊息失敗");
                        let _ = self
                            .chat
                            .send(
                                &msg.conversation_id,
                                &format!("處理這則訊息時出錯：{err:?}"),
                                msg.thread_id.as_deref(),
                                None,
                                MessageFormat::Plain,
                            )
                            .await;
                    }
                }
                _ = &mut ctrl_c => {
                    // teloxide 的 dispatcher 自己也裝了 ctrlc handler（見
                    // run_dispatcher 的 enable_ctrlc_handler），但那只會關掉
                    // dispatcher 本身，不會讓這個訊息迴圈跟著結束——tokio 的
                    // ctrl_c() 支援多個併發監聽者，這裡自己再收一次訊號才能
                    // 真的跳出迴圈、往下跑收尾。
                    tracing::info!("收到 Ctrl+C，收工中…");
                    break;
                }
            }
        }

        dispatcher.abort();
        scheduler_handle.abort();
        mcp_handle.abort();
        Ok(())
    }

    async fn route(&self, msg: &IncomingMessage) -> anyhow::Result<()> {
        if commands::looks_like_command(&msg.text) {
            if msg.sender_id != self.config.chat.admin_id.to_string() {
                tracing::warn!(
                    sender = %msg.sender_id, admin = self.config.chat.admin_id,
                    "丟棄指令：僅 admin 可下 slash 指令"
                );
                return Ok(());
            }
            tracing::info!(text = %msg.text, "指令");
            let reply = self.dispatch_command(msg).await;
            self.chat
                .send(&msg.conversation_id, &reply, msg.thread_id.as_deref(), None, MessageFormat::Plain)
                .await?;
            return Ok(());
        }

        let chat_id: i64 = msg.conversation_id.parse().unwrap_or_default();
        if msg.is_group && !msg.mentioned && self.config.chat.require_mention_for(chat_id) {
            tracing::debug!(chat_id = %msg.conversation_id, "靜默丟棄未 @ 機器人的群組訊息");
            return Ok(());
        }

        if msg.thread_id.is_some() && self.route_in_thread(msg).await? {
            return Ok(());
        }

        self.brain.handle(msg).await
    }

    async fn dispatch_command(&self, msg: &IncomingMessage) -> String {
        let agent_names: Vec<&str> = self.config.enabled_agents().keys().copied().collect();
        let candidates = self.store.list_enabled_project_candidates().await.unwrap_or_default();
        let project_names: Vec<&str> = candidates.iter().map(|c| c.name.as_str()).collect();
        let thread_id = msg.thread_id.as_deref();

        match commands::take_reset(&msg.text) {
            Take::Ok(()) => return self.brain.reload_session(&msg.conversation_id, thread_id).await,
            Take::Usage => return commands::RESET_USAGE.to_string(),
            Take::NotMatched => {}
        }
        match commands::take_bypass(&msg.text) {
            Take::Ok(on) => {
                self.bypass.store(on, Ordering::Relaxed);
                return format!("bypass 已{}。", if on { "開啟" } else { "關閉" });
            }
            Take::Usage => return commands::BYPASS_USAGE.to_string(),
            Take::NotMatched => {}
        }
        match commands::take_agent(&msg.text, &agent_names) {
            Take::Ok(agent) => return self.brain.switch_agent(&msg.conversation_id, thread_id, &agent).await,
            Take::Usage => return commands::agent_usage(&agent_names),
            Take::NotMatched => {}
        }
        match commands::take_project_switch(&msg.text, &project_names) {
            Take::Ok(name) => {
                return self.brain.switch_project(&msg.conversation_id, thread_id, &name).await
            }
            Take::Usage => return commands::project_switch_usage(&project_names),
            Take::NotMatched => {}
        }
        match commands::take_task(&msg.text, &agent_names) {
            Take::Ok(task) => return self.open_task_topic(msg, task).await,
            Take::Usage => return commands::task_usage(&agent_names),
            Take::NotMatched => {}
        }
        match commands::take_close(&msg.text) {
            Take::Ok(()) => return self.close_topic(msg).await,
            Take::Usage => return commands::CLOSE_USAGE.to_string(),
            Take::NotMatched => {}
        }
        if let Some(system) = commands::take_system(&msg.text) {
            return self.brain.set_system_prompt(&msg.conversation_id, thread_id, &system).await;
        }
        match commands::take_remember(&msg.text) {
            Take::Ok(cmd) => return self.handle_remember(msg, cmd).await,
            Take::Usage => return commands::REMEMBER_USAGE.to_string(),
            Take::NotMatched => {}
        }

        commands::run(self.store.pool(), &msg.text).await
    }

    async fn handle_remember(&self, msg: &IncomingMessage, cmd: commands::RememberCmd) -> String {
        use telebrain::db::userdata::{MemoryAddError, UserDataStore, MEMORY_MAX_CHARS, MEMORY_MAX_COUNT};
        let ud = UserDataStore::new(self.store.pool().clone());
        let chat_id = msg.conversation_id.as_str();
        let thread_id = msg.thread_id.as_deref();
        match cmd {
            commands::RememberCmd::Add { content, global } => {
                let (scope_chat, scope_thread) = if global {
                    (None, None)
                } else {
                    (Some(chat_id), thread_id)
                };
                match ud.add_memory(&content, scope_chat, scope_thread).await {
                    Ok(id) => {
                        self.brain
                            .notify_memory_added(&content, scope_chat, scope_thread)
                            .await;
                        format!("已新增長期記憶 #{id}：{content}")
                    }
                    Err(MemoryAddError::Empty) => "錯誤：記憶內容不能是空的。".to_string(),
                    Err(MemoryAddError::TooLong) => {
                        format!("錯誤：單筆記憶最多 {MEMORY_MAX_CHARS} 字。")
                    }
                    Err(MemoryAddError::AtLimit) => {
                        format!("錯誤：長期記憶已達上限 {MEMORY_MAX_COUNT} 筆，請先 /remember remove。")
                    }
                    Err(MemoryAddError::Db(err)) => format!("錯誤：{err}"),
                }
            }
            commands::RememberCmd::List => match ud.list_memories(Some(chat_id), thread_id).await {
                Ok(rows) if rows.is_empty() => "目前沒有長期記憶。".to_string(),
                Ok(rows) => rows
                    .iter()
                    .map(|r| {
                        if r.is_global {
                            format!("#{}: [全域] {}", r.id, r.content)
                        } else {
                            format!("#{}: {}", r.id, r.content)
                        }
                    })
                    .collect::<Vec<_>>()
                    .join("\n"),
                Err(err) => format!("錯誤：{err}"),
            },
            commands::RememberCmd::Remove(id) => {
                match ud.remove_memory(id, Some(chat_id), thread_id, false).await {
                    Ok(true) => format!("已刪除長期記憶 #{id}。"),
                    Ok(false) => format!("錯誤：找不到長期記憶 #{id}。"),
                    Err(err) => format!("錯誤：{err}"),
                }
            }
        }
    }

    /// 關閉目前 topic：Telegram close + 刪 sessions 列。General／home 拒絕。
    async fn close_topic(&self, msg: &IncomingMessage) -> String {
        let is_main = self
            .config
            .chat
            .is_main_chat(&msg.conversation_id, msg.thread_id.as_deref());
        if !commands::topic_close_allowed(msg.thread_id.as_deref(), is_main) {
            if msg.thread_id.is_none() {
                return commands::CLOSE_USAGE.to_string();
            }
            return commands::CLOSE_HOME_REJECTED.to_string();
        }
        let thread_id = msg.thread_id.as_deref().expect("topic_close_allowed 保證有 thread_id");
        self.brain.close_topic(&msg.conversation_id, thread_id).await
    }

    /// 在下指令當下的 chat 開新 topic、登記 session，並自動執行原句。
    async fn open_task_topic(&self, msg: &IncomingMessage, task: TaskCommand) -> String {
        let (project, title) = self.brain.extract_task(&task.description).await;
        let thread_id = match self.chat.open_thread(&msg.conversation_id, &title).await {
            Ok(id) => id,
            Err(err) => return format!("開新 topic 失敗：{err}"),
        };
        if let Err(err) = self
            .brain
            .open_thread_session(&msg.conversation_id, &thread_id, project.clone(), task.agent.as_deref())
            .await
        {
            return format!("開新 topic 的 session 失敗：{err}");
        }
        tracing::info!(
            thread_id, chat_id = %msg.conversation_id,
            project = project.as_ref().map(|p| p.name.as_str()),
            agent = task.agent.as_deref(),
            "slash /task 開了 topic"
        );

        let brain = self.brain.clone();
        let chat_id = msg.conversation_id.clone();
        let description = task.description.clone();
        let thread_for_task = thread_id.clone();
        tokio::spawn(async move {
            brain.run_in_thread(&chat_id, &thread_for_task, &description).await;
        });

        let agent_shown = task.agent.unwrap_or_else(|| self.config.brain.agent.clone());
        format!(
            "已在目前聊天開了新 topic（thread={thread_id}，agent={agent_shown}）。後續請在那個 topic 裡繼續說。"
        )
    }

    /// 任務 topic 裡的訊息：餵給既有 session，不建 run。
    async fn route_in_thread(&self, msg: &IncomingMessage) -> anyhow::Result<bool> {
        let thread_id = msg.thread_id.as_deref().expect("route_in_thread 只在 thread_id 存在時呼叫");
        if !self.brain.knows_session(&msg.conversation_id, Some(thread_id)).await {
            return Ok(false);
        }
        if self.brain.is_busy(&msg.conversation_id, Some(thread_id)).await {
            self.chat
                .send(&msg.conversation_id, "還在跑，等它回報完再說。", Some(thread_id), None, MessageFormat::Plain)
                .await?;
            return Ok(true);
        }
        self.brain.handle(msg).await?;
        Ok(true)
    }

    async fn shutdown(&self) {
        tracing::info!("收工中…");
        self.brain.aclose().await;
        for backend in self.backends.values() {
            backend.aclose().await;
        }
        let _ = self.chat.stop().await;
        self.store.close().await;
    }
}

fn hello(config: &Config) -> String {
    let mut lines = vec![format!(
        "telebrain 起來了。大腦：{}{}",
        config.brain.agent,
        config.brain.model.as_deref().map(|m| format!("（{m}）")).unwrap_or_default()
    )];
    let mut names: Vec<&str> = config.enabled_agents().keys().copied().collect();
    names.sort();
    let available = if names.is_empty() { "（沒有）".to_string() } else { names.join(", ") };
    lines.push(format!("可用 agent：{available}"));
    if config.permissions.bypass_default {
        lines.push("⚠️ Bypass 模式由 config.yaml 開機啟用中。用 /bypass off 關閉。".to_string());
    }
    lines.join("\n")
}

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    // 把 `log` crate 的紀錄橋接進 tracing——teloxide 內部（例如 polling
    // listener 的重試訊息）用的是 `log::info!`，沒橋接的話這裡完全看不到。
    tracing_log::LogTracer::init().expect("LogTracer 只能 init 一次");

    let file_appender = tracing_appender::rolling::daily("logs", "telebrain.log");
    let (file_writer, _log_guard) = tracing_appender::non_blocking(file_appender);
    // `_log_guard` 綁在 main() 的 scope；non_blocking writer 靠它在程式結束
    // 時 flush 剩餘 buffer，drop 掉會讓 writer 提早停工，故意不用 `_` 開頭
    // 以外的方式丟棄。

    let env_filter = || {
        tracing_subscriber::EnvFilter::try_from_default_env()
            .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info"))
    };
    use tracing_subscriber::layer::SubscriberExt;
    use tracing_subscriber::util::SubscriberInitExt;
    tracing_subscriber::registry()
        .with(env_filter())
        .with(tracing_subscriber::fmt::layer())
        .with(tracing_subscriber::fmt::layer().with_writer(file_writer).with_ansi(false))
        .init();

    let config_path = std::env::args()
        .nth(1)
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("config.yaml"));

    let config = Config::load(&config_path)?;
    tracing::info!(
        agent = %config.brain.agent,
        chats = config.chat.allowed.len(),
        "telebrain 設定載入成功"
    );

    let app = App::build(config).await?;
    let result = app.run().await;
    app.shutdown().await;
    result
}
