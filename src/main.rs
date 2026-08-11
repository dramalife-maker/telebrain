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

/// 明確 bind MCP server 的 port，讓啟動失敗（尤其 port 被佔用）當場就有
/// 具體錯誤可回報，不必依賴 `wait_for_mcp_port` 的 30 秒逾時才發現。
async fn bind_mcp_listener(host: &str, port: u16) -> anyhow::Result<tokio::net::TcpListener> {
    tokio::net::TcpListener::bind((host, port)).await.map_err(|err| {
        if err.kind() == std::io::ErrorKind::AddrInUse {
            anyhow::anyhow!("MCP server 啟動失敗：port {port} 已被其他程式佔用")
        } else {
            anyhow::anyhow!("MCP server 啟動失敗（{host}:{port}）：{err}")
        }
    })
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

    /// `shutdown_signal`：收工訊號來源。前景模式傳 Ctrl+C；tray 模式傳
    /// 監聽 `watch` channel 的 future，由選單「結束」觸發同一顆
    /// sender——兩種模式走同一條下面的收工路徑，不重複收工邏輯。
    async fn run(&self, shutdown_signal: impl std::future::Future<Output = ()>) -> anyhow::Result<()> {
        let listener = bind_mcp_listener(&self.config.mcp.host, self.config.mcp.port).await?;
        let mcp_handle = tokio::spawn(telebrain::mcp::server::serve_on(listener, self.mcp_router.clone()));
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
        // （STATUS_CONTROL_C_EXIT），完全跳過下面的收工邏輯。前景模式呼叫端
        // 傳入的正是這種 `tokio::signal::ctrl_c()` future；同理，這裡只能
        // pin 一次、借用給每輪 select!，不能在分支裡重新建立。
        let mut shutdown_signal = std::pin::pin!(shutdown_signal);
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
                _ = &mut shutdown_signal => {
                    // teloxide 的 dispatcher 自己也裝了 ctrlc handler（見
                    // run_dispatcher 的 enable_ctrlc_handler），但那只會關掉
                    // dispatcher 本身，不會讓這個訊息迴圈跟著結束——這裡自己
                    // 再收一次收工訊號才能真的跳出迴圈、往下跑收尾。
                    tracing::info!("收到收工訊號，收工中…");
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

/// 初始化 tracing。前景模式只寫 stdout；tray 模式只寫 `log_dir` 下的
/// 每日輪替檔（無 console，寫 stdout 沒有意義且會在 FreeConsole 後遺失）。
/// 回傳的 guard 必須留在呼叫端 scope 內，drop 掉會讓 non-blocking writer
/// 提早停工、遺失尚未 flush 的紀錄。
fn init_tracing(log_dir: Option<&std::path::Path>) -> Option<tracing_appender::non_blocking::WorkerGuard> {
    // 不手動呼叫 `tracing_log::LogTracer::init()`：`tracing-subscriber`
    // 預設啟用 `tracing-log` feature，`.init()` 內部已經會呼叫
    // `log::set_logger` 把 `log` crate 的紀錄橋接進 tracing（teloxide
    // 內部用 `log::info!` 的訊息因此仍看得到）；手動再呼叫一次會讓
    // `log::set_logger` 被呼叫兩次而 panic（`SetLoggerError`）。
    let env_filter = || {
        tracing_subscriber::EnvFilter::try_from_default_env()
            .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info"))
    };
    use tracing_subscriber::layer::SubscriberExt;
    use tracing_subscriber::util::SubscriberInitExt;

    match log_dir {
        None => {
            tracing_subscriber::registry()
                .with(env_filter())
                .with(tracing_subscriber::fmt::layer())
                .init();
            None
        }
        Some(dir) => {
            let file_appender = tracing_appender::rolling::daily(dir, "telebrain.log");
            let (file_writer, guard) = tracing_appender::non_blocking(file_appender);
            tracing_subscriber::registry()
                .with(env_filter())
                .with(tracing_subscriber::fmt::layer().with_writer(file_writer).with_ansi(false))
                .init();
            Some(guard)
        }
    }
}

fn main() -> anyhow::Result<()> {
    let cli = telebrain::cli::parse(std::env::args().skip(1));

    #[cfg(windows)]
    if cli.tray {
        return run_tray(cli);
    }

    run_foreground(cli)
}

/// 前景 console 模式：行為與現行release完全一致——stdout log、
/// Ctrl+C 收工、`config.yaml` 相對於 cwd 的預設路徑。
fn run_foreground(cli: telebrain::cli::CliArgs) -> anyhow::Result<()> {
    let _log_guard = init_tracing(None);
    let config_path = cli.config_path.unwrap_or_else(|| PathBuf::from("config.yaml"));

    let runtime = tokio::runtime::Runtime::new()?;
    runtime.block_on(async move {
        let config = Config::load(&config_path)?;
        tracing::info!(
            agent = %config.brain.agent,
            chats = config.chat.allowed.len(),
            "telebrain 設定載入成功"
        );

        let app = App::build(config).await?;
        let result = app.run(async { let _ = tokio::signal::ctrl_c().await; }).await;
        app.shutdown().await;
        result
    })
}

/// tray 模式：脫離 console → 單一實例檢查 → log 寫檔 → 載設定 → 背景
/// thread 跑 tokio runtime（現有 `App::run`/`App::build`）→ 主執行緒跑
/// tao 事件迴圈（tray 圖示與選單）。啟動期任何失敗都用對話框呈現＋非零
/// exit，因為沒有 console 可看 stderr。
#[cfg(windows)]
fn run_tray(cli: telebrain::cli::CliArgs) -> anyhow::Result<()> {
    use std::sync::mpsc;
    use telebrain::tray;

    tray::free_console();

    let _instance_guard = match tray::acquire_single_instance() {
        Ok(guard) => guard,
        Err(()) => {
            tray::show_message_box("telebrain", tray::ALREADY_RUNNING_MESSAGE, false);
            std::process::exit(1);
        }
    };

    let appdata = match std::env::var_os("APPDATA") {
        Some(v) => PathBuf::from(v),
        None => {
            tray::show_message_box("telebrain", "找不到 %APPDATA% 環境變數，無法決定預設設定檔路徑。", true);
            std::process::exit(1);
        }
    };
    let config_path = tray::resolve_config_path(cli.config_path.as_deref(), &appdata);

    if !config_path.exists() {
        tray::show_message_box(
            "telebrain",
            &format!("找不到設定檔：{}\n請先建立這個檔案再啟動。", config_path.display()),
            true,
        );
        std::process::exit(1);
    }

    let log_dir = config_path
        .parent()
        .map(|p| p.join("logs"))
        .unwrap_or_else(|| PathBuf::from("logs"));
    if let Err(err) = std::fs::create_dir_all(&log_dir) {
        tray::show_message_box(
            "telebrain",
            &format!("無法建立 log 目錄 {}：{err}", log_dir.display()),
            true,
        );
        std::process::exit(1);
    }
    let _log_guard = init_tracing(Some(&log_dir));

    let exe_path = std::env::current_exe().ok();
    let initial_auto_start = tray::autostart_is_enabled();

    // `shutdown_tx` 由 tray「結束」選項與（若未來需要）其他來源觸發；
    // `App::run` 只認得 watch channel 被寫入，不關心是誰寫的。
    let (shutdown_tx, shutdown_rx) = tokio::sync::watch::channel(false);
    let (exit_notify_tx, exit_notify_rx) = mpsc::channel::<()>();
    let (worker_result_tx, worker_result_rx) = mpsc::channel::<anyhow::Result<()>>();
    // 事件迴圈就緒後才會填入；背景 thread 在那之前不會啟動（見下方
    // `on_ready`），所以不會有競態視窗漏掉早期失敗通知。
    let proxy_slot: Arc<std::sync::Mutex<Option<tray::TrayEventProxy>>> =
        Arc::new(std::sync::Mutex::new(None));
    let proxy_slot_for_worker = proxy_slot.clone();

    let worker_config_path = config_path.clone();
    std::thread::spawn(move || {
        let notify_failure = |message: String| {
            if let Some(proxy) = proxy_slot_for_worker.lock().unwrap().as_ref() {
                proxy.notify_worker_failed(message);
            }
        };
        let runtime = match tokio::runtime::Runtime::new() {
            Ok(rt) => rt,
            Err(err) => {
                let message = format!("啟動失敗：建立 tokio runtime 失敗：{err}");
                tracing::error!(%message);
                notify_failure(message.clone());
                let _ = worker_result_tx.send(Err(anyhow::anyhow!(message)));
                let _ = exit_notify_tx.send(());
                return;
            }
        };
        let result = runtime.block_on(async move {
            let config = Config::load(&worker_config_path)?;
            tracing::info!(
                agent = %config.brain.agent,
                chats = config.chat.allowed.len(),
                "telebrain 設定載入成功"
            );
            let app = App::build(config).await?;
            let mut shutdown_rx = shutdown_rx;
            let result = app
                .run(async move {
                    let _ = shutdown_rx.changed().await;
                })
                .await;
            app.shutdown().await;
            result
        });
        if let Err(err) = &result {
            let message = format!("telebrain 啟動失敗：{err:?}");
            tracing::error!(%message);
            notify_failure(message);
        }
        let _ = worker_result_tx.send(result);
        let _ = exit_notify_tx.send(());
    });

    // tao 事件迴圈跑在主執行緒，`!` 回傳型別代表它只會透過
    // `ControlFlow::ExitWithCode`（見選單「結束」分支或
    // `UserEvent::WorkerFailed` 分支）結束。`on_ready` 在事件迴圈建立完成
    // 後、開始跑之前執行，把 proxy 交給背景 thread 用，確保背景 thread
    // 啟動失敗時一定有 proxy 可用（不會有競態視窗）。
    tray::run_event_loop(
        initial_auto_start,
        move |proxy| {
            *proxy_slot.lock().unwrap() = Some(proxy);
        },
        move |action| match action {
            tray::TrayAction::OpenConfig => {
                let _ = open::that(&config_path);
                false
            }
            tray::TrayAction::OpenLogDir => {
                let _ = open::that(&log_dir);
                false
            }
            tray::TrayAction::ToggleAutoStart => {
                let currently_enabled = tray::autostart_is_enabled();
                let Some(exe) = exe_path.as_ref() else { return false };
                let command = format!("\"{}\" --tray", exe.display());
                let _ = tray::autostart_set_enabled(!currently_enabled, &command);
                false
            }
            tray::TrayAction::Exit => {
                let _ = shutdown_tx.send(true);
                // 等背景 thread 真正跑完既有的收工路徑（brain／backends／
                // MCP server 都關閉）才讓事件迴圈退出；`App::run` 的收工
                // 邏輯本身是 `await` 完成式的，這裡阻塞等它一次性做完。
                let _ = exit_notify_rx.recv();
                if let Ok(Err(err)) = worker_result_rx.try_recv() {
                    tracing::error!(?err, "收工時回報錯誤");
                }
                true
            }
        },
    )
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

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn bind_mcp_listener_port已佔用時錯誤訊息含port號() {
        let first = tokio::net::TcpListener::bind(("127.0.0.1", 0)).await.unwrap();
        let port = first.local_addr().unwrap().port();

        let err = bind_mcp_listener("127.0.0.1", port).await.unwrap_err();
        let message = err.to_string();
        assert!(message.contains(&port.to_string()), "錯誤訊息應含 port 號，實際：{message}");
        assert!(message.contains("已被其他程式佔用"));
    }
}
