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
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

use telebrain::agents::acp::AcpBackend;
use telebrain::agents::base::{AgentBackend, McpServerRef};
use telebrain::agents::profiles::get_profile;
use telebrain::brain::{Brain, BrainOptions};
use telebrain::chat::telegram::{
    InboxActionResult, InboxCallbackAction, TelegramAdapter, api_url_override_from_env,
    run_dispatcher,
};
use telebrain::chat::{ChatAdapter, IncomingMessage, MessageFormat};
use telebrain::commands::{self, Take, TaskCommand};
use telebrain::config::{AgentProfileName, Config};
use telebrain::db::store::Store;
use telebrain::db::userdata::UserDataStore;
use telebrain::mcp::relay::ReplyRelay;
use telebrain::mcp::tools::{MCP_SERVER_NAME, Tools};
use telebrain::scheduler::{Scheduler, SchedulerOptions};
use telebrain::sessions::SessionRegistry;
use telebrain::telegram_user::ReceiveDeps;

/// 設定頁（與正常模式掛載它的 MCP listener）一律只綁 loopback，
/// 無視 `McpConfig.host` 的外部位址（見 settings-web-ui spec）。
const SETTINGS_BIND_HOST: &str = "127.0.0.1";

/// 跨執行緒共享「目前設定頁 URL」；`supervise()` 在設定模式啟動、以及正常
/// 模式 MCP server 就緒時各更新一次，供 tray 視窗層（`--tray` 模式）讀取
/// 當下該 navigate 到哪個網址。`clone()` 共享同一份底層狀態。
#[derive(Clone, Default)]
struct SettingsUrl(Arc<std::sync::Mutex<Option<String>>>);

impl SettingsUrl {
    fn set(&self, url: String) {
        *self.0.lock().unwrap() = Some(url);
    }

    fn get(&self) -> Option<String> {
        self.0.lock().unwrap().clone()
    }
}

/// 桌面視窗的 app 殼網址；`view` 為 `status` 或 `settings`。
fn app_shell_url(host: &str, port: u16, view: &str) -> String {
    format!("http://{host}:{port}/?view={view}")
}

fn profile_name(profile: AgentProfileName) -> &'static str {
    match profile {
        AgentProfileName::ClaudeCode => "claude-code",
        AgentProfileName::Cursor => "cursor",
        AgentProfileName::Kiro => "kiro",
        AgentProfileName::Codex => "codex",
        AgentProfileName::Agy => "agy",
    }
}

fn build_backends(config: &Config) -> anyhow::Result<HashMap<String, Arc<dyn AgentBackend>>> {
    let mut backends: HashMap<String, Arc<dyn AgentBackend>> = HashMap::new();
    for (name, agent) in config.enabled_agents() {
        let profile = get_profile(profile_name(agent.profile))?;
        let backend = AcpBackend::new(
            agent.effective_command().to_string(),
            agent.effective_args(),
            profile,
        );
        backends.insert(name.to_string(), Arc::new(backend));
    }
    Ok(backends)
}

/// 明確 bind MCP server 的 port，讓啟動失敗（尤其 port 被佔用）當場就有
/// 具體錯誤可回報，不必依賴 `wait_for_mcp_port` 的 30 秒逾時才發現。
async fn bind_mcp_listener(host: &str, port: u16) -> anyhow::Result<tokio::net::TcpListener> {
    tokio::net::TcpListener::bind((host, port))
        .await
        .map_err(|err| {
            if err.kind() == std::io::ErrorKind::AddrInUse {
                anyhow::anyhow!("MCP server 啟動失敗：port {port} 已被其他程式佔用")
            } else {
                anyhow::anyhow!("MCP server 啟動失敗（{host}:{port}）：{err}")
            }
        })
}

/// 套用預檢：saved MCP port 若等於本 process 仍佔用的正式 listen，跳過試綁。
fn should_skip_mcp_bind_probe(saved_port: u16, currently_bound: Option<(&str, u16)>) -> bool {
    match currently_bound {
        Some((host, port)) => host == SETTINGS_BIND_HOST && port == saved_port,
        None => false,
    }
}

/// 試綁 saved MCP port；`currently_bound` 為本 process 現役正式 listen（設定模式傳 `None`）。
async fn probe_mcp_port_available(
    saved_port: u16,
    currently_bound: Option<(&str, u16)>,
) -> Result<(), String> {
    if should_skip_mcp_bind_probe(saved_port, currently_bound) {
        return Ok(());
    }
    let listener = bind_mcp_listener(SETTINGS_BIND_HOST, saved_port)
        .await
        .map_err(|err| err.to_string())?;
    drop(listener);
    Ok(())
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

/// MCP server task 啟動後的步驟結果收尾：`Err` 時先 abort 該 task 並等它結束
/// （listener 隨 task 釋放，port 可立即重綁），再回傳原錯誤；`Ok` 時把 handle 交還呼叫端。
async fn release_mcp_on_error<T>(
    mcp_handle: tokio::task::JoinHandle<anyhow::Result<()>>,
    result: anyhow::Result<T>,
) -> anyhow::Result<(T, tokio::task::JoinHandle<anyhow::Result<()>>)> {
    match result {
        Ok(value) => Ok((value, mcp_handle)),
        Err(err) => {
            mcp_handle.abort();
            let _ = mcp_handle.await;
            Err(err)
        }
    }
}

/// DB 檔所在目錄：canonicalize 後的 parent。
/// bare filename（parent 為空）時為 process cwd。
fn resolve_data_dir(db_path: &std::path::Path) -> PathBuf {
    db_path
        .canonicalize()
        .unwrap_or_else(|_| db_path.to_path_buf())
        .parent()
        .filter(|p| !p.as_os_str().is_empty())
        .map(|p| p.to_path_buf())
        .unwrap_or_else(|| std::env::current_dir().unwrap_or_else(|_| PathBuf::from(".")))
}

/// 大腦的 cwd：空目錄，不得指向任何 repo。
fn brain_workdir(db_path: &std::path::Path) -> anyhow::Result<String> {
    let dir = resolve_data_dir(db_path).join(".brain");
    std::fs::create_dir_all(&dir)?;
    Ok(dir.to_string_lossy().to_string())
}

/// 分類用空工作目錄：`<data_dir>/.brain/inbox-classifier`（與 brain 的空 cwd 同型）。
/// ACP `session/new` 的 `cwd` 必須是絕對路徑。
fn classifier_workdir(data_dir: &std::path::Path) -> anyhow::Result<String> {
    let dir = data_dir.join(".brain").join("inbox-classifier");
    std::fs::create_dir_all(&dir)?;
    let abs = dir.canonicalize().unwrap_or_else(|_| {
        if dir.is_absolute() {
            dir
        } else {
            std::env::current_dir()
                .unwrap_or_else(|_| PathBuf::from("."))
                .join(dir)
        }
    });
    Ok(abs.to_string_lossy().to_string())
}

struct App {
    config: Config,
    chat: Arc<TelegramAdapter>,
    store: Arc<Store>,
    /// 控制台即時事件中心；與主資料庫 update hook 共用。
    events: Arc<telebrain::settings::EventHub>,
    brain: Arc<Brain>,
    scheduler: Arc<Scheduler>,
    heartbeat: Arc<telebrain::heartbeat::Heartbeat>,
    backends: HashMap<String, Arc<dyn AgentBackend>>,
    mcp_router: axum::Router,
    /// 與 DB 同目錄；user-client session 與 inbox 檔案根。
    data_dir: PathBuf,
    /// 收訊與設定頁 recent-dialogs 共用快照。
    receive_hub: Arc<telebrain::telegram_user::ReceiveHub>,
    /// digest 執行依賴；`run()` 的排程 tick 與 MCP `inbox_digest_run` 共用同一份
    /// （含同一把序列化 lock）。
    digest_deps: telebrain::inbox::runtime::DigestRuntimeDeps,
    /// Inbox 共用操作（add/dismiss/restore）與候選列表；未啟用時為 None。
    inbox_actions: Option<Arc<telebrain::inbox::actions::InboxActions>>,
}

/// 設定頁「套用並重啟」的請求；結果由 supervisor 在重建完成（或失敗）後回覆。
struct ApplyRequest {
    result_tx: tokio::sync::oneshot::Sender<Result<(), String>>,
}

/// `App::run` 的結束原因。
enum RunEnd {
    Shutdown,
    /// 套用請求；`mcp_handle` 仍在跑，好讓 HTTP 回應先送出再拆 listener。
    Apply {
        req: ApplyRequest,
        mcp_handle: tokio::task::JoinHandle<anyhow::Result<()>>,
    },
}

struct AppDiscussionHandle {
    chat: Arc<TelegramAdapter>,
    inbox_tx: tokio::sync::mpsc::UnboundedSender<IncomingMessage>,
    brain: Arc<Brain>,
}

#[async_trait::async_trait]
impl telebrain::settings::AdviceDiscussionHandle for AppDiscussionHandle {
    async fn send_bot_message(
        &self,
        chat_id: i64,
        thread_id: Option<i64>,
        reply_to_id: i64,
        text: &str,
    ) -> Result<i64, anyhow::Error> {
        let sent_id_str = self
            .chat
            .send(
                &chat_id.to_string(),
                text,
                thread_id.map(|t| t.to_string()).as_deref(),
                Some(&reply_to_id.to_string()),
                MessageFormat::Plain,
            )
            .await?;
        let id = sent_id_str.parse::<i64>()?;
        Ok(id)
    }

    fn queue_incoming(&self, msg: IncomingMessage) -> Result<(), anyhow::Error> {
        self.inbox_tx.send(msg).map_err(|e| anyhow::anyhow!("{e}"))
    }

    async fn is_busy(&self, chat_id: i64, thread_id: Option<i64>) -> bool {
        self.brain
            .is_busy(
                &chat_id.to_string(),
                thread_id.map(|t| t.to_string()).as_deref(),
            )
            .await
    }
}

/// 給設定路由的 apply 回呼：把請求轉交 supervisor，等重建結果。
fn apply_callback(
    apply_tx: tokio::sync::mpsc::Sender<ApplyRequest>,
) -> telebrain::settings::ApplyCallback {
    Arc::new(move || {
        let tx = apply_tx.clone();
        Box::pin(async move {
            let (result_tx, result_rx) = tokio::sync::oneshot::channel();
            tx.send(ApplyRequest { result_tx })
                .await
                .map_err(|_| "主程序已停止，無法套用".to_string())?;
            result_rx
                .await
                .unwrap_or_else(|_| Err("主程序已停止，無法套用".to_string()))
        })
    })
}

/// 開一顆暫時的 Store 讀取設定（連線本身已套用 schema 與一次性 YAML
/// import），讀完立刻關閉；不與 `App::build` 共用連線，維持「每個階段各自
/// 開關 DB」的既有模式（`probe_normal_start` 早已如此，`App::build` 內部
/// 也是自己 `Store::connect`）。
async fn open_and_load_settings(
    db_path: &std::path::Path,
) -> anyhow::Result<telebrain::db::settings::LoadOutcome> {
    let store = Store::connect(db_path).await?;
    let outcome = telebrain::db::settings::load(store.pool()).await?;
    store.close().await;
    Ok(outcome)
}

const FIRST_RUN_NOTICE: &str = "尚未建立設定，填好後按儲存即可";

/// 設定模式：只起 127.0.0.1 ephemeral port 的設定 listener，完整 runtime
/// 不啟動。回傳 `true` 表示 apply 成功、應重試正常啟動；`false` 表示收到收工訊號。
async fn run_setup_mode(
    db_path: &std::path::Path,
    apply_tx: &tokio::sync::mpsc::Sender<ApplyRequest>,
    apply_rx: &mut tokio::sync::mpsc::Receiver<ApplyRequest>,
    shutdown_signal: &mut std::pin::Pin<&mut impl std::future::Future<Output = ()>>,
    on_setup_mode: &dyn Fn(&str, &str),
    reason: String,
    settings_pending_apply: &Arc<AtomicBool>,
) -> anyhow::Result<bool> {
    let listener = tokio::net::TcpListener::bind((SETTINGS_BIND_HOST, 0)).await?;
    let url = format!("http://{}/?view=settings", listener.local_addr()?);
    tracing::warn!(%url, %reason, "進入設定模式：完整服務未啟動，請由設定頁修正設定");
    on_setup_mode(&url, &reason);

    // 設定 API 在 setup 模式下也要能讀寫，所以這裡另開一個 Store 專供
    // `settings_pool` 用；`store: None` 只影響記憶／專案等其他 API 的 503 gate。
    let events = telebrain::settings::EventHub::new();
    let store = Store::connect_with_events(db_path, Some(events.clone())).await?;
    let state = telebrain::settings::SettingsState {
        db_path: Arc::new(db_path.to_path_buf()),
        settings_pool: store.pool().clone(),
        bound_by_us: None,
        apply: apply_callback(apply_tx.clone()),
        runtime: Arc::new(std::sync::Mutex::new(
            telebrain::settings::RuntimeStatus::setup(reason.clone()),
        )),
        settings_pending_apply: settings_pending_apply.clone(),
        started_at: std::time::Instant::now(),
        store: None,
        login_backend_factory: telebrain::settings::default_login_backend_factory(),
        pending_user_login: Arc::new(std::sync::Mutex::new(None)),
        recent_dialogs_provider: telebrain::settings::default_recent_dialogs_provider(),
        receive_health_provider: telebrain::settings::default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: events.clone(),
    };
    let server = tokio::spawn(telebrain::mcp::server::serve_on(
        listener,
        telebrain::settings::router(state),
    ));

    let mut applied = false;
    loop {
        tokio::select! {
            _ = shutdown_signal.as_mut() => break,
            req = apply_rx.recv() => {
                let Some(req) = req else { break };
                match probe_normal_start(db_path, None).await {
                    Ok(()) => {
                        let _ = req.result_tx.send(Ok(()));
                        // 等 HTTP 回應送出後再拆 listener，否則套用成功的回應會被連線中斷吃掉。
                        tokio::time::sleep(Duration::from_millis(150)).await;
                        applied = true;
                        break;
                    }
                    Err(message) => {
                        let _ = req.result_tx.send(Err(message));
                    }
                }
            }
        }
    }
    server.abort();
    events.shutdown_and_join().await;
    store.close().await;
    Ok(applied)
}

/// 在設定模式／正常模式套用前預檢：載入設定、試綁正式 port（可豁免本 process 現役 listen）、試建 `App`。
/// 成功後立刻 shutdown 釋放資源，真正的啟動由 `supervise` 下一輪負責。
/// `currently_bound`：本 process 仍佔用的正式 MCP listen；設定模式傳 `None`。
async fn probe_normal_start(
    db_path: &std::path::Path,
    currently_bound: Option<(&str, u16)>,
) -> Result<(), String> {
    let outcome = open_and_load_settings(db_path)
        .await
        .map_err(|err| err.to_string())?;
    let config = match outcome {
        telebrain::db::settings::LoadOutcome::Loaded(config) => *config,
        telebrain::db::settings::LoadOutcome::Empty => return Err(FIRST_RUN_NOTICE.to_string()),
        telebrain::db::settings::LoadOutcome::Invalid(msg) => return Err(msg),
    };
    probe_mcp_port_available(config.mcp.port, currently_bound).await?;
    let app = App::build(config, db_path)
        .await
        .map_err(|err| format!("重建失敗：{err:?}"))?;
    app.shutdown().await;
    Ok(())
}

/// Shutdown／Apply 收工前等待 in-flight session task 的上限。
const SESSION_TASK_DRAIN_TIMEOUT: Duration = Duration::from_secs(60);

/// 一般訊息（非 admin slash 指令）的 mention 閘門、`route_in_thread`、`brain.handle`
/// 與錯誤回覆；簽名不依賴 `&App`，可供 `JoinSet::spawn` 使用。
/// `chat` 在正式路徑為 `TelegramAdapter`，測試注入 `dyn ChatAdapter` mock。
async fn handle_routed_message(
    brain: Arc<Brain>,
    chat: Arc<dyn ChatAdapter>,
    config: Config,
    msg: IncomingMessage,
) {
    if let Err(err) = handle_routed_message_inner(&brain, chat.as_ref(), &config, &msg).await {
        tracing::error!(chat_id = %msg.conversation_id, ?err, "處理訊息失敗");
        let _ = chat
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

async fn handle_routed_message_inner(
    brain: &Brain,
    chat: &dyn ChatAdapter,
    config: &Config,
    msg: &IncomingMessage,
) -> anyhow::Result<()> {
    let chat_id: i64 = msg.conversation_id.parse().unwrap_or_default();
    if msg.is_group && !msg.mentioned && config.chat.require_mention_for(chat_id) {
        tracing::debug!(chat_id = %msg.conversation_id, "靜默丟棄未 @ 機器人的群組訊息");
        return Ok(());
    }

    if msg.thread_id.is_some() && route_in_thread(brain, chat, msg).await? {
        return Ok(());
    }

    brain.handle(msg).await
}

/// 任務 topic 裡的訊息：餵給既有 session，不建 run。
async fn route_in_thread(
    brain: &Brain,
    chat: &dyn ChatAdapter,
    msg: &IncomingMessage,
) -> anyhow::Result<bool> {
    let thread_id = msg
        .thread_id
        .as_deref()
        .expect("route_in_thread 只在 thread_id 存在時呼叫");
    if !brain
        .knows_session(&msg.conversation_id, Some(thread_id))
        .await
    {
        return Ok(false);
    }
    if brain.is_busy(&msg.conversation_id, Some(thread_id)).await {
        chat.send(
            &msg.conversation_id,
            "還在跑，等它回報完再說。",
            Some(thread_id),
            None,
            MessageFormat::Plain,
        )
        .await?;
        return Ok(true);
    }
    brain.handle(msg).await?;
    Ok(true)
}

/// 在 `timeout` 內反覆 `join_next` 直到 JoinSet 清空；逾時則記錄並返回，不 abort 剩餘 task。
async fn drain_session_tasks(session_tasks: &mut tokio::task::JoinSet<()>, timeout: Duration) {
    let pending = session_tasks.len();
    if pending == 0 {
        return;
    }
    tracing::info!(pending, "等待 session task 完成…");
    match tokio::time::timeout(timeout, async {
        while let Some(res) = session_tasks.join_next().await {
            if let Err(err) = res {
                tracing::error!(?err, "session task 異常結束（panic）");
            }
        }
    })
    .await
    {
        Ok(()) => {}
        Err(_) => {
            let remaining = session_tasks.len();
            tracing::warn!(
                remaining,
                timeout_secs = timeout.as_secs(),
                "session task 未在逾時內完成，收工繼續進行"
            );
            // JoinSet::Drop 會 abort；detach 後剩餘 task 隨 runtime 收工結束。
            session_tasks.detach_all();
        }
    }
}

impl App {
    async fn build(config: Config, db_path: &std::path::Path) -> anyhow::Result<Self> {
        let events = telebrain::settings::EventHub::new();
        let store = Arc::new(Store::connect_with_events(db_path, Some(events.clone())).await?);
        let chat = TelegramAdapter::with_api_url_override(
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
            api_url_override_from_env()?,
        );
        // 啟動時驗證；有值時收訊改走 feed（見 telegram_user::spawn_receive_if_ready）。
        let _inbox_test_feed = telebrain::inbox::inbox_test_feed_url_from_env()?;

        let backends = build_backends(&config)?;
        let brain_agent = config.brain.agent.clone();
        let brain_backend = backends
            .get(&brain_agent)
            .ok_or_else(|| anyhow::anyhow!("brain.agent {brain_agent:?} 沒有對應的 backend"))?
            .clone();
        let workdir = brain_workdir(db_path)?;

        let mcp_ref = McpServerRef {
            name: MCP_SERVER_NAME.to_string(),
            // listener 一律綁 127.0.0.1；agent 端連線位址跟 bind 一致，不跟
            // 可能是 0.0.0.0 的 mcp.host 走。
            url: format!("http://127.0.0.1:{}/mcp", config.mcp.port),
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
            self_repo,
            session_backend_builder: telebrain::brain::default_acp_session_backend_builder(),
        }));
        let data_dir = resolve_data_dir(db_path);
        let receive_hub = Arc::new(telebrain::telegram_user::ReceiveHub::new());

        let (digest_home_chat, digest_home_thread) = config.chat.hello_destination();
        let send_confirm: telebrain::inbox::runtime::SendConfirmFn = Arc::new({
            let chat = chat.clone();
            let home_chat = digest_home_chat.clone();
            let home_thread = digest_home_thread.clone();
            move |list| {
                let chat = chat.clone();
                let home_chat = home_chat.clone();
                let home_thread = home_thread.clone();
                let list = list.clone();
                tokio::task::block_in_place(move || {
                    tokio::runtime::Handle::current().block_on(chat.send_confirm_list(
                        &home_chat,
                        home_thread.as_deref(),
                        &list,
                    ))
                })
                .map_err(|e| e.to_string())
            }
        });
        let notify_failure: telebrain::inbox::runtime::NotifyFailureFn = Arc::new({
            let chat = chat.clone();
            let home_chat = digest_home_chat.clone();
            let home_thread = digest_home_thread.clone();
            move |msg: &str| {
                let chat = chat.clone();
                let home_chat = home_chat.clone();
                let home_thread = home_thread.clone();
                let msg = msg.to_string();
                tokio::task::block_in_place(move || {
                    tokio::runtime::Handle::current().block_on(chat.send(
                        &home_chat,
                        &msg,
                        home_thread.as_deref(),
                        None,
                        MessageFormat::Plain,
                    ))
                })
                .map(|_id| ())
                .map_err(|e| e.to_string())
            }
        });
        let classifier_cwd = classifier_workdir(&data_dir)?;
        let mut digest_deps = telebrain::inbox::runtime::DigestRuntimeDeps {
            receive_hub: receive_hub.clone(),
            classifier_agent_name: config.brain.agent.clone(),
            classifier_cwd,
            send_confirm,
            notify_failure,
            lock: Arc::new(tokio::sync::Mutex::new(())),
            advice_runner: None,
        };
        let digest_runner = Arc::new(telebrain::inbox::runtime::InboxDigestRunner::new(
            store.clone(),
            data_dir.clone(),
            digest_deps.clone(),
        ));
        let tools = Tools::new(
            userdata.clone(),
            config
                .enabled_agents()
                .keys()
                .map(|s| s.to_string())
                .collect(),
            config.scheduler.timezone.clone(),
            relay.clone(),
            Some(registry.clone()),
            config.chat.group_id,
            config.chat.home_thread_id,
            Some(scheduler.clone()),
            data_dir.clone(),
            Some(digest_runner),
        )
        .with_heartbeat_file(
            std::path::Path::new(&workdir).join(telebrain::heartbeat::HEARTBEAT_FILE),
        );
        let mcp_router = telebrain::mcp::server::build_router(tools, relay, &config.mcp.token);

        let oversized_fetch: Arc<dyn telebrain::brain::OversizedDocumentFetch> = {
            let bot_user_id_provider: telebrain::telegram_user::BotUserIdProvider = {
                let chat = chat.clone();
                Arc::new(move || chat.bot_user_id())
            };
            Arc::new(telebrain::telegram_user::MtprotoDocumentFetch::new(
                (*receive_hub).clone(),
                bot_user_id_provider,
            ))
        };

        let brain = Arc::new(Brain::new(BrainOptions {
            backend: brain_backend,
            chat: chat.clone(),
            store: store.clone(),
            config: config.brain.clone(),
            group_id: config.chat.group_id,
            home_thread_id: config.chat.home_thread_id,
            mcp: Some(mcp_ref),
            workdir: workdir.clone(),
            agent_catalog: config.agents.clone(),
            registry,
            agent_name: brain_agent,
            backends: backends.clone(),
            session_backend_builder: telebrain::brain::default_acp_session_backend_builder(),
            fetch: Some(oversized_fetch),
        }));

        let advice_analyzer = Arc::new(telebrain::inbox::advice::AcpAdviceAnalyzer::new(
            config.clone(),
        ));
        let advice_runner = Arc::new(
            telebrain::inbox::advice::AdviceRunner::new(
                telebrain::inbox::inbox_root(&data_dir),
                store.pool().clone(),
                advice_analyzer,
                brain.clone(),
            )
            .with_source_hub(receive_hub.clone())
            .with_chat(chat.clone()),
        );
        digest_deps.advice_runner = Some(advice_runner);

        let heartbeat = Arc::new(telebrain::heartbeat::Heartbeat::new(
            brain.clone(),
            store.pool().clone(),
            PathBuf::from(workdir),
        ));

        let inbox_actions = if config.inbox.user_client_configured {
            let todo_cwd = {
                let dir = data_dir.join(".brain").join("inbox-todo-sink");
                std::fs::create_dir_all(&dir)?;
                dir.to_string_lossy().into_owned()
            };
            Some(Arc::new(telebrain::inbox::actions::InboxActions::new(
                telebrain::inbox::inbox_root(&data_dir),
                store.pool().clone(),
                userdata.clone(),
                config.inbox.todo_destination,
                todo_cwd,
                config.brain.agent.clone(),
                config.inbox.todo_mcp_name.clone(),
                config.inbox.todo_mcp_url.clone(),
                config.inbox.todo_mcp_token.clone(),
                config.inbox.todo_instruction.clone(),
            )))
        } else {
            None
        };

        Ok(Self {
            config,
            chat,
            store,
            events,
            brain,
            scheduler,
            heartbeat,
            backends,
            mcp_router,
            data_dir,
            receive_hub,
            digest_deps,
            inbox_actions,
        })
    }

    /// `shutdown_signal`：收工訊號來源。前景模式傳 Ctrl+C；tray 模式傳
    /// 監聽 `watch` channel 的 future，由選單「結束」觸發同一顆
    /// sender——兩種模式走同一條下面的收工路徑，不重複收工邏輯。
    ///
    /// `listener` 由呼叫端（`supervise`）事先綁定——綁定失敗是進設定模式的
    /// 分流依據，必須在進入 run 之前完成。`router` 是已 merge 設定頁路由的
    /// 完整 router。
    async fn run(
        &self,
        listener: tokio::net::TcpListener,
        router: axum::Router,
        shutdown_signal: &mut std::pin::Pin<&mut impl std::future::Future<Output = ()>>,
        apply_rx: &mut tokio::sync::mpsc::Receiver<ApplyRequest>,
        on_settings_ready: &dyn Fn(&str),
    ) -> anyhow::Result<RunEnd> {
        let mcp_handle = tokio::spawn(telebrain::mcp::server::serve_on(listener, router));
        let started = async {
            // 設定頁與 MCP 同 listener，一律綁 loopback；就緒探測也走 loopback。
            wait_for_mcp_port(SETTINGS_BIND_HOST, self.config.mcp.port).await?;
            tracing::info!(
                bind = %format!("{SETTINGS_BIND_HOST}:{}", self.config.mcp.port),
                url = %self.config.mcp.url(),
                "MCP server 就緒"
            );
            on_settings_ready(&app_shell_url(
                SETTINGS_BIND_HOST,
                self.config.mcp.port,
                "status",
            ));

            self.chat.start().await?;
            let group_id = self.config.chat.group_id.to_string();
            self.chat.preflight(&group_id).await?;

            self.brain.start().await?;
            tracing::info!("大腦就緒");
            Ok(())
        }
        .await;
        let ((), mcp_handle) = release_mcp_on_error(mcp_handle, started).await?;

        // Inbox 確認清單的 add／dismiss 按鈕：依設定寫入目的地／標記狀態，
        // 完全不經過 `ChatAdapter::ask` 的 pending map。
        if let Some(actions) = self.inbox_actions.as_ref() {
            let actions = actions.clone();
            let advice_actions = actions.clone();
            self.chat.set_inbox_handler(Arc::new(move |cb| {
                let actions = actions.clone();
                Box::pin(async move {
                    match cb.action {
                        InboxCallbackAction::Done => InboxActionResult::AlreadyProcessed,
                        InboxCallbackAction::Add => {
                            actions
                                .add(cb.chat_id, cb.thread_id.as_deref(), cb.message_id)
                                .await
                        }
                        InboxCallbackAction::Dismiss => {
                            actions
                                .dismiss(cb.chat_id, cb.thread_id.as_deref(), cb.message_id)
                                .await
                        }
                    }
                })
            }));
            self.chat.set_advice_handler(Arc::new(move |cb| {
                let actions = advice_actions.clone();
                Box::pin(async move {
                    actions
                        .answer_advice_press(
                            cb.advice_id,
                            cb.action,
                            cb.message_chat_id,
                            cb.message_id,
                        )
                        .await
                })
            }));
        }

        let mut dispatcher = tokio::spawn(run_dispatcher(self.chat.clone()));
        let sync_control = self.store.sync();
        let sync_handle = tokio::spawn(telebrain::todo_sync::engine::run_sync_loop(
            sync_control.clone(),
            self.store.pool().clone(),
        ));
        let scheduler_handle = tokio::spawn({
            let scheduler = self.scheduler.clone();
            async move { scheduler.run_forever().await }
        });
        let heartbeat_handle = tokio::spawn({
            let heartbeat = self.heartbeat.clone();
            async move { heartbeat.run_forever().await }
        });
        let data_dir = self.data_dir.clone();
        let inbox_handle = tokio::spawn({
            let store = self.store.clone();
            // 與 `Tools::inbox_digest_run` 共用同一份 deps（含同一把序列化 lock），
            // 避免排程 tick 與 MCP 強制執行同時跑造成雙寫 summary／雙送確認。
            let deps = self.digest_deps.clone();
            async move {
                telebrain::inbox::runtime::run_forever(
                    store,
                    data_dir,
                    std::time::Duration::from_secs(30),
                    deps,
                )
                .await
            }
        });
        let doc_downloads_handle = tokio::spawn({
            let store = self.store.clone();
            async move {
                telebrain::doc_downloads::run_forever(store, std::time::Duration::from_secs(86_400))
                    .await
            }
        });

        let (receive_shutdown_tx, receive_shutdown_rx) = tokio::sync::watch::channel(false);
        let receive_hub = Arc::clone(&self.receive_hub);
        let receive_flags = telebrain::telegram_user::ReceiveLoopFlags::default();
        let session_file = telebrain::inbox::session_file_path(&self.data_dir);
        let inbox_root = telebrain::inbox::inbox_root(&self.data_dir);
        let inbox_cfg_snapshot = Arc::new(std::sync::Mutex::new(self.config.inbox.clone()));
        let full_config_snapshot = Arc::new(std::sync::Mutex::new(self.config.clone()));
        let store_for_persist = self.store.clone();
        let chat_for_alert = self.chat.clone();
        let (alert_chat, alert_thread) = self.config.chat.hello_destination();
        let bound_port = self.config.mcp.port;
        let receive_handle = telebrain::telegram_user::spawn_receive_if_ready(
            &self.config.inbox,
            ReceiveDeps {
                load_config: {
                    let snap = Arc::clone(&inbox_cfg_snapshot);
                    move || snap.lock().unwrap().clone()
                },
                persist_config: {
                    let inbox_snap = Arc::clone(&inbox_cfg_snapshot);
                    let full_snap = Arc::clone(&full_config_snapshot);
                    move |inbox| {
                        *inbox_snap.lock().unwrap() = inbox.clone();
                        let mut full = full_snap.lock().unwrap();
                        full.inbox = inbox.clone();
                        let to_save = full.clone();
                        let store = store_for_persist.clone();
                        tokio::spawn(async move {
                            if let Err(err) = telebrain::db::settings::save(
                                store.pool(),
                                &to_save,
                                Some((SETTINGS_BIND_HOST, bound_port)),
                            )
                            .await
                            {
                                tracing::error!(?err, "收訊耗盡後寫回設定失敗");
                            }
                        });
                    }
                },
                on_alert: move || {
                    let chat = chat_for_alert.clone();
                    let alert_chat = alert_chat.clone();
                    let alert_thread = alert_thread.clone();
                    tokio::spawn(async move {
                        let _ = chat
                            .send(
                                &alert_chat,
                                "Inbox user-client session 失效，請至設定頁重新登入。",
                                alert_thread.as_deref(),
                                None,
                                MessageFormat::Plain,
                            )
                            .await;
                    });
                },
                session_file,
                inbox_root,
                hub: (*receive_hub).clone(),
                flags: receive_flags,
                shutdown: receive_shutdown_rx,
            },
        );

        let (hello_chat, hello_thread) = self.config.chat.hello_destination();
        let hello_sent = self
            .chat
            .send(
                &hello_chat,
                &hello(&self.config),
                hello_thread.as_deref(),
                None,
                MessageFormat::Plain,
            )
            .await
            .map(|_| ())
            .map_err(anyhow::Error::from);
        let ((), mcp_handle) = release_mcp_on_error(mcp_handle, hello_sent).await?;

        let mut stream = self.chat.listen();
        let mut session_tasks: tokio::task::JoinSet<()> = tokio::task::JoinSet::new();
        use futures::StreamExt;
        // shutdown_signal 由呼叫端 pin 好傳進來，這裡每輪 select! 用
        // `as_mut()` 借用——不能重新建立 future：贏家分支執行完那一刻，其餘
        // 分支（含重新建立的 ctrl_c 訂閱）連同 OS handler 訂閱一起被 drop；
        // 只要 Windows 剛好在兩次進入 select! 之間（例如 route() 還在
        // await）送 CTRL_C_EVENT，tokio 的 handler 因為找不到活著的訂閱者，
        // 會回報「沒處理」，讓 Windows 直接用預設動作把整個 process 砍掉
        // （STATUS_CONTROL_C_EXIT），完全跳過下面的收工邏輯。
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
                    if commands::looks_like_command(&msg.text) {
                        if let Err(err) = self.route(&msg).await {
                            tracing::error!(chat_id = %msg.conversation_id, ?err, "處理指令失敗");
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
                    } else {
                        let brain = self.brain.clone();
                        let chat: Arc<dyn ChatAdapter> = self.chat.clone();
                        let config = self.config.clone();
                        session_tasks.spawn(async move {
                            handle_routed_message(brain, chat, config, msg).await;
                        });
                    }
                }
                Some(res) = session_tasks.join_next() => {
                    if let Err(err) = res {
                        tracing::error!(?err, "session task 異常結束（panic）");
                    }
                }
                req = apply_rx.recv() => {
                    let Some(req) = req else { continue };
                    tracing::info!("收到套用並重啟請求，收工後以新設定重建");
                    drain_session_tasks(&mut session_tasks, SESSION_TASK_DRAIN_TIMEOUT).await;
                    sync_control.request_stop();
                    let _ = sync_handle.await;
                    dispatcher.abort();
                    scheduler_handle.abort();
                    heartbeat_handle.abort();
                    inbox_handle.abort();
                    doc_downloads_handle.abort();
                    let _ = receive_shutdown_tx.send(true);
                    if let Some(handle) = &receive_handle {
                        handle.abort();
                    }
                    // 先不 abort mcp：supervise 要等套用結果寫回 HTTP 回應後再拆。
                    return Ok(RunEnd::Apply { req, mcp_handle });
                }
                _ = shutdown_signal.as_mut() => {
                    // teloxide 的 dispatcher 自己也裝了 ctrlc handler（見
                    // run_dispatcher 的 enable_ctrlc_handler），但那只會關掉
                    // dispatcher 本身，不會讓這個訊息迴圈跟著結束——這裡自己
                    // 再收一次收工訊號才能真的跳出迴圈、往下跑收尾。
                    tracing::info!("收到收工訊號，收工中…");
                    break;
                }
            }
        }

        drain_session_tasks(&mut session_tasks, SESSION_TASK_DRAIN_TIMEOUT).await;
        sync_control.request_stop();
        let _ = sync_handle.await;
        dispatcher.abort();
        scheduler_handle.abort();
        heartbeat_handle.abort();
        inbox_handle.abort();
        doc_downloads_handle.abort();
        let _ = receive_shutdown_tx.send(true);
        if let Some(handle) = &receive_handle {
            handle.abort();
        }
        mcp_handle.abort();
        Ok(RunEnd::Shutdown)
    }

    /// Admin-only slash 指令；一般訊息由主迴圈 spawn `handle_routed_message`。
    async fn route(&self, msg: &IncomingMessage) -> anyhow::Result<()> {
        debug_assert!(
            commands::looks_like_command(&msg.text),
            "route() 只處理 slash 指令"
        );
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
            .send(
                &msg.conversation_id,
                &reply,
                msg.thread_id.as_deref(),
                None,
                MessageFormat::Plain,
            )
            .await?;
        Ok(())
    }

    async fn dispatch_command(&self, msg: &IncomingMessage) -> String {
        let agent_names: Vec<&str> = self.config.enabled_agents().keys().copied().collect();
        let candidates = self
            .store
            .list_enabled_project_candidates()
            .await
            .unwrap_or_default();
        let project_names: Vec<&str> = candidates.iter().map(|c| c.name.as_str()).collect();
        let thread_id = msg.thread_id.as_deref();

        match commands::take_reset(&msg.text) {
            Take::Ok(()) => {
                return self
                    .brain
                    .reload_session(&msg.conversation_id, thread_id)
                    .await;
            }
            Take::Usage => return commands::RESET_USAGE.to_string(),
            Take::NotMatched => {}
        }
        match commands::take_agent(&msg.text, &agent_names) {
            Take::Ok(agent) => {
                return self
                    .brain
                    .switch_agent(&msg.conversation_id, thread_id, &agent)
                    .await;
            }
            Take::Usage => return commands::agent_usage(&agent_names),
            Take::NotMatched => {}
        }
        match commands::take_project_switch(&msg.text, &project_names) {
            Take::Ok(name) => {
                return self
                    .brain
                    .switch_project(&msg.conversation_id, thread_id, &name)
                    .await;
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
            return self
                .brain
                .set_system_prompt(&msg.conversation_id, thread_id, &system)
                .await;
        }
        match commands::take_remember(&msg.text) {
            Take::Ok(cmd) => return self.handle_remember(msg, cmd).await,
            Take::Usage => return commands::REMEMBER_USAGE.to_string(),
            Take::NotMatched => {}
        }

        commands::run(self.store.pool(), &msg.text).await
    }

    async fn handle_remember(&self, msg: &IncomingMessage, cmd: commands::RememberCmd) -> String {
        use telebrain::db::userdata::{
            MEMORY_MAX_CHARS, MEMORY_MAX_COUNT, MemoryAddError, MemoryUpdateError, UserDataStore,
        };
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
                        format!(
                            "錯誤：長期記憶已達上限 {MEMORY_MAX_COUNT} 筆，請先 /remember remove。"
                        )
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
            commands::RememberCmd::Update { id, content } => {
                match ud
                    .update_memory_scoped(id, &content, Some(chat_id), thread_id, false)
                    .await
                {
                    Ok(row) => {
                        self.brain
                            .notify_memory_updated(
                                &row.content,
                                row.chat_id.as_deref(),
                                row.message_thread_id.as_deref(),
                            )
                            .await;
                        format!("已更新長期記憶 #{id}：{}", row.content)
                    }
                    Err(MemoryUpdateError::Empty) => "錯誤：記憶內容不能是空的。".to_string(),
                    Err(MemoryUpdateError::TooLong) => {
                        format!("錯誤：單筆記憶最多 {MEMORY_MAX_CHARS} 字。")
                    }
                    Err(MemoryUpdateError::NotFound) => {
                        format!("錯誤：找不到長期記憶 #{id}。")
                    }
                    Err(MemoryUpdateError::Db(err)) => format!("錯誤：{err}"),
                }
            }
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
        let thread_id = msg
            .thread_id
            .as_deref()
            .expect("topic_close_allowed 保證有 thread_id");
        self.brain
            .close_topic(&msg.conversation_id, thread_id)
            .await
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
            .open_thread_session(
                &msg.conversation_id,
                &thread_id,
                project.clone(),
                task.agent.as_deref(),
            )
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
            brain
                .run_in_thread(&chat_id, &thread_for_task, &description)
                .await;
        });

        let agent_shown = task
            .agent
            .unwrap_or_else(|| self.config.brain.agent.clone());
        format!(
            "已在目前聊天開了新 topic（thread={thread_id}，agent={agent_shown}）。後續請在那個 topic 裡繼續說。"
        )
    }

    async fn shutdown(&self) {
        tracing::info!("收工中…");
        self.brain.aclose().await;
        for backend in self.backends.values() {
            backend.aclose().await;
        }
        let _ = self.chat.stop().await;
        // 先結束事件背景任務，再關 store：watcher 持有 SettingsState／pool 的 Arc。
        self.events.shutdown_and_join().await;
        self.store.close().await;
    }
}

/// 初始化 tracing。前景模式只寫 stdout；tray 模式只寫 `log_dir` 下的
/// 每日輪替檔（無 console，寫 stdout 沒有意義且會在 FreeConsole 後遺失）。
/// 回傳的 guard 必須留在呼叫端 scope 內，drop 掉會讓 non-blocking writer
/// 提早停工、遺失尚未 flush 的紀錄。
fn init_tracing(
    log_dir: Option<&std::path::Path>,
) -> Option<tracing_appender::non_blocking::WorkerGuard> {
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
                .with(
                    tracing_subscriber::fmt::layer()
                        .with_writer(file_writer)
                        .with_ansi(false),
                )
                .init();
            let today = chrono::Local::now().date_naive();
            for prefix in [
                telebrain::logging::TELEBRAIN_LOG_PREFIX,
                telebrain::logging::ACP_STDERR_LOG_PREFIX,
            ] {
                match telebrain::logging::purge_old_daily_logs(
                    dir,
                    prefix,
                    today,
                    telebrain::logging::DEFAULT_RETAIN_DAYS,
                ) {
                    Ok(0) => {}
                    Ok(n) => tracing::info!(
                        deleted = n,
                        prefix,
                        retain_days = telebrain::logging::DEFAULT_RETAIN_DAYS,
                        "已清除過期每日紀錄"
                    ),
                    Err(err) => tracing::warn!(error = %err, prefix, "清除過期每日紀錄失敗"),
                }
            }
            Some(guard)
        }
    }
}

fn main() -> anyhow::Result<()> {
    let cli = telebrain::cli::parse(std::env::args().skip(1));

    // Windows 上 tray 是預設（見 `CliArgs::wants_tray`）：安裝後的捷徑不帶
    // 參數，那條路徑必須給到 GUI 而不是 console 視窗。其他平台沒有 tray
    // 實作，一律前景。
    #[cfg(windows)]
    if cli.wants_tray() {
        return run_tray(cli);
    }

    run_foreground(cli)
}

fn take_pending_apply(flag: &AtomicBool) -> bool {
    flag.swap(false, Ordering::SeqCst)
}

fn restore_pending_apply(flag: &AtomicBool, previous: bool) {
    if previous {
        flag.store(true, Ordering::SeqCst);
    }
}

/// 兩段式啟動的監督迴圈：設定缺失／無效或 MCP port 被佔用時進設定模式
/// （只跑 127.0.0.1 ephemeral port 的設定 listener）；正常路徑起完整
/// runtime，設定路由 merge 進 MCP server 同一 listener。收到 apply 時
/// 收工後以新設定重建；收到收工訊號才返回。
async fn supervise(
    db_path: PathBuf,
    mut shutdown_signal: std::pin::Pin<&mut impl std::future::Future<Output = ()>>,
    on_setup_mode: &dyn Fn(&str, &str),
    on_settings_ready: &dyn Fn(&str),
) -> anyhow::Result<()> {
    let (apply_tx, mut apply_rx) = tokio::sync::mpsc::channel::<ApplyRequest>(4);
    let settings_pending_apply = Arc::new(AtomicBool::new(false));
    loop {
        let outcome = open_and_load_settings(&db_path).await?;
        let config = match outcome {
            telebrain::db::settings::LoadOutcome::Loaded(config) => *config,
            telebrain::db::settings::LoadOutcome::Empty => {
                let entered = run_setup_mode(
                    &db_path,
                    &apply_tx,
                    &mut apply_rx,
                    &mut shutdown_signal,
                    on_setup_mode,
                    FIRST_RUN_NOTICE.to_string(),
                    &settings_pending_apply,
                )
                .await?;
                if !entered {
                    return Ok(());
                }
                continue;
            }
            telebrain::db::settings::LoadOutcome::Invalid(msg) => {
                let entered = run_setup_mode(
                    &db_path,
                    &apply_tx,
                    &mut apply_rx,
                    &mut shutdown_signal,
                    on_setup_mode,
                    msg,
                    &settings_pending_apply,
                )
                .await?;
                if !entered {
                    return Ok(());
                }
                continue;
            }
        };
        tracing::info!(
            agent = %config.brain.agent,
            chats = config.chat.allowed.len(),
            "telebrain 設定載入成功"
        );
        let listener = match bind_mcp_listener(SETTINGS_BIND_HOST, config.mcp.port).await {
            Ok(listener) => listener,
            Err(err) => {
                let entered = run_setup_mode(
                    &db_path,
                    &apply_tx,
                    &mut apply_rx,
                    &mut shutdown_signal,
                    on_setup_mode,
                    format!("{err:?}"),
                    &settings_pending_apply,
                )
                .await?;
                if !entered {
                    return Ok(());
                }
                continue;
            }
        };

        let app = match App::build(config, &db_path).await {
            Ok(app) => app,
            Err(err) => {
                // build 失敗（例如 DB）視同設定問題，進設定模式讓使用者修。
                let entered = run_setup_mode(
                    &db_path,
                    &apply_tx,
                    &mut apply_rx,
                    &mut shutdown_signal,
                    on_setup_mode,
                    format!("{err:?}"),
                    &settings_pending_apply,
                )
                .await?;
                if !entered {
                    return Ok(());
                }
                continue;
            }
        };
        let schedule_drafter = Arc::new(telebrain::schedule_draft::AcpScheduleDrafter::new(
            app.store.pool().clone(),
            app.config.brain.agent.clone(),
            app.config.brain.model.clone(),
        ));
        let runtime = Arc::new(std::sync::Mutex::new(
            telebrain::settings::RuntimeStatus::setup("啟動中")
                .with_schedule_drafter(schedule_drafter),
        ));
        let discussion_handle = Arc::new(AppDiscussionHandle {
            chat: app.chat.clone(),
            inbox_tx: app.chat.inbox_sender(),
            brain: app.brain.clone(),
        });
        let settings = telebrain::settings::router(telebrain::settings::SettingsState {
            db_path: Arc::new(db_path.clone()),
            settings_pool: app.store.pool().clone(),
            // 實際 listen 位址（loopback），供儲存驗證豁免自己佔用的 port。
            bound_by_us: Some((SETTINGS_BIND_HOST.to_string(), app.config.mcp.port)),
            apply: apply_callback(apply_tx.clone()),
            runtime: runtime.clone(),
            settings_pending_apply: settings_pending_apply.clone(),
            started_at: std::time::Instant::now(),
            store: Some(app.store.clone()),
            login_backend_factory: telebrain::settings::default_login_backend_factory(),
            pending_user_login: Arc::new(std::sync::Mutex::new(None)),
            recent_dialogs_provider: app.receive_hub.provider(),
            receive_health_provider: app.receive_hub.health_provider(),
            inbox_actions: app.inbox_actions.clone(),
            advice_discussion_handle: Some(discussion_handle),
            connector_suggester: Some(Arc::new(
                telebrain::todo_sync::suggest::AcpConnectorSuggester::new(app.config.clone()),
            )),
            events: app.events.clone(),
        });
        let mut router = app.mcp_router.clone().merge(settings);
        if telebrain::test_ticks::enabled() {
            tracing::warn!(
                env = telebrain::test_ticks::TELEBRAIN_TEST_TICK_TRIGGERS_ENV,
                "已啟用測試用 tick 觸發路由（僅契約測試）"
            );
            router = router.merge(telebrain::test_ticks::router(
                app.heartbeat.clone(),
                app.digest_deps.advice_runner.clone(),
                app.store.clone(),
                app.data_dir.clone(),
            ));
        }
        let previous_pending_apply = AtomicBool::new(false);
        let on_ready = |url: &str| {
            let previous = take_pending_apply(&settings_pending_apply);
            previous_pending_apply.store(previous, Ordering::SeqCst);
            runtime.lock().unwrap().mark_running();
            on_settings_ready(url);
        };
        match app
            .run(
                listener,
                router,
                &mut shutdown_signal,
                &mut apply_rx,
                &on_ready,
            )
            .await
        {
            Ok(RunEnd::Shutdown) => {
                app.shutdown().await;
                return Ok(());
            }
            Ok(RunEnd::Apply { req, mcp_handle }) => {
                app.shutdown().await;
                // 正常模式套用：預檢新設定後回覆 HTTP，再拆舊 listener，下一輪重建。
                // 失敗不退回設定模式（狀態機單向：設定→正常；反向需重開 process）。
                match probe_normal_start(&db_path, Some((SETTINGS_BIND_HOST, app.config.mcp.port)))
                    .await
                {
                    Ok(()) => {
                        let _ = req.result_tx.send(Ok(()));
                        tokio::time::sleep(Duration::from_millis(150)).await;
                        mcp_handle.abort();
                        // 等 task 結束、listener 釋放後才進下一輪重綁同一個 port。
                        let _ = mcp_handle.await;
                        continue;
                    }
                    Err(message) => {
                        let _ = req.result_tx.send(Err(message.clone()));
                        tokio::time::sleep(Duration::from_millis(150)).await;
                        mcp_handle.abort();
                        anyhow::bail!("套用失敗，請重新啟動 telebrain：{message}");
                    }
                }
            }
            Err(err) => {
                // run() 前段（MCP 就緒探測、chat.start/preflight、brain.start、
                // hello 訊息）任何一步失敗都代表這份設定實際跑不起來（例如
                // token 無效、group_id 沒把 bot 拉進群），跟 App::build 失敗
                // 同樣視為設定問題，回設定模式讓使用者修，而不是直接關閉整個
                // process。main loop 本身只回 Ok 分支，不會走到這裡。
                app.shutdown().await;
                restore_pending_apply(
                    &settings_pending_apply,
                    previous_pending_apply.load(Ordering::SeqCst),
                );
                let entered = run_setup_mode(
                    &db_path,
                    &apply_tx,
                    &mut apply_rx,
                    &mut shutdown_signal,
                    on_setup_mode,
                    format!("{err:?}"),
                    &settings_pending_apply,
                )
                .await?;
                if !entered {
                    return Ok(());
                }
                continue;
            }
        }
    }
}

/// 前景 console 模式：stdout log、Ctrl+C 收工、`telebrain.db` 相對於 cwd 的
/// 預設路徑。設定異常或 port 衝突時進設定模式（URL 見 log）。
/// `TELEBRAIN_LOG_DIR` 若已設定，同時寫入該目錄下的每日輪替檔（供 PM2 等
/// 無法轉發子行程 stdout 的監護程序讀取）。
fn run_foreground(cli: telebrain::cli::CliArgs) -> anyhow::Result<()> {
    let log_dir = std::env::var("TELEBRAIN_LOG_DIR").ok().map(PathBuf::from);
    let _log_guard = init_tracing(log_dir.as_deref());
    let db_path = cli.db_path.unwrap_or_else(|| PathBuf::from("telebrain.db"));
    #[cfg(windows)]
    telebrain::tray::enable_ctrl_c();

    let runtime = tokio::runtime::Runtime::new()?;
    runtime.block_on(async move {
        let shutdown = std::pin::pin!(async {
            let _ = tokio::signal::ctrl_c().await;
        });
        let on_setup_mode = |_url: &str, _reason: &str| {};
        let on_settings_ready = |_url: &str| {};
        supervise(db_path, shutdown, &on_setup_mode, &on_settings_ready).await
    })
}

/// tray 模式：脫離 console → 單一實例檢查 → log 寫檔 → 載設定 → 背景
/// thread 跑 tokio runtime（現有 `App::run`/`App::build`）→ Tauri 主執行緒
/// 跑 tray 圖示、選單與（設定模式／「開啟視窗」觸發的）app 殼視窗。
/// 啟動期任何失敗都用對話框呈現＋非零 exit，因為沒有 console 可看 stderr。
#[cfg(windows)]
fn run_tray(cli: telebrain::cli::CliArgs) -> anyhow::Result<()> {
    use std::sync::mpsc;
    use tauri::Manager;
    use telebrain::tray;

    tray::free_console();

    let _instance_guard = match tray::acquire_single_instance() {
        Ok(guard) => guard,
        Err(_) => {
            tray::show_message_box("telebrain", tray::ALREADY_RUNNING_MESSAGE, false);
            std::process::exit(1);
        }
    };

    let appdata = match std::env::var_os("APPDATA") {
        Some(v) => PathBuf::from(v),
        None => {
            tray::show_message_box(
                "telebrain",
                "找不到 %APPDATA% 環境變數，無法決定預設資料庫路徑。",
                true,
            );
            std::process::exit(1);
        }
    };
    let db_path = tray::resolve_db_path(cli.db_path.as_deref(), &appdata);

    let log_dir = db_path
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
    // `on_menu_event` 要求回呼是 `Sync`；`mpsc::Receiver` 只有 `Send`，包一層
    // Mutex 換取 Sync（Exit 只會被點一次，鎖競爭不是問題）。
    let exit_notify_rx = std::sync::Mutex::new(exit_notify_rx);
    let worker_result_rx = std::sync::Mutex::new(worker_result_rx);

    // `settings_url` 記錄 supervise() 當下實際在跑的設定頁網址（設定模式的
    // ephemeral URL，或正常模式的 `/settings`），供之後（tray 選單「開啟
    // 設定頁」、設定模式自動彈出視窗）讀取當下該 navigate 到哪裡。
    let settings_url = SettingsUrl::default();
    let settings_url_for_worker = settings_url.clone();

    let worker_db_path = db_path;
    let tauri_app = tauri::Builder::default()
        .setup(move |app| {
            let handle = app.handle().clone();
            let settings_url_for_menu = settings_url.clone();

            let tray = tray::build_tray(
                app.handle(),
                initial_auto_start,
                move |app_handle, action| {
                    match action {
                        tray::TrayAction::OpenSettings => {
                            // `WebviewWindowBuilder::build()` 在 Windows 上若從
                            // 同步的 menu event handler 內呼叫可能 deadlock
                            // （見 tray::window 文件），故派到獨立 thread 執行。
                            if let Some(url) = settings_url_for_menu.get() {
                                let app_handle = app_handle.clone();
                                std::thread::spawn(move || {
                                    tray::show_settings_window_or_report(&app_handle, &url);
                                });
                            }
                        }
                        tray::TrayAction::OpenBrowser => {
                            let url = settings_url_for_menu.get();
                            std::thread::spawn(move || {
                                tray::open_browser_or_report(url.as_deref());
                            });
                        }
                        tray::TrayAction::ToggleAutoStart => {
                            let currently_enabled = tray::autostart_is_enabled();
                            if let Some(exe) = exe_path.as_ref() {
                                let command = format!("\"{}\" --tray", exe.display());
                                let _ = tray::autostart_set_enabled(!currently_enabled, &command);
                            }
                        }
                        tray::TrayAction::Exit => {
                            let _ = shutdown_tx.send(true);
                            // 等背景 thread 真正跑完既有的收工路徑（brain／
                            // backends／MCP server 都關閉）才真正結束 process；
                            // `App::run` 的收工邏輯本身是 `await` 完成式的，
                            // 這裡阻塞等它一次性做完。
                            let _ = exit_notify_rx.lock().unwrap().recv();
                            if let Ok(Err(err)) = worker_result_rx.lock().unwrap().try_recv() {
                                tracing::error!(?err, "收工時回報錯誤");
                            }
                            app_handle.exit(0);
                        }
                    }
                },
            )?;
            app.manage(tray);

            std::thread::spawn(move || {
                let handle_for_setup_mode = handle.clone();
                let notify_failure = move |message: String| {
                    tracing::error!(%message);
                    tray::show_message_box("telebrain", &message, true);
                    handle.exit(1);
                };
                let runtime = match tokio::runtime::Runtime::new() {
                    Ok(rt) => rt,
                    Err(err) => {
                        let message = format!("啟動失敗：建立 tokio runtime 失敗：{err}");
                        notify_failure(message.clone());
                        let _ = worker_result_tx.send(Err(anyhow::anyhow!(message)));
                        let _ = exit_notify_tx.send(());
                        return;
                    }
                };
                let result = runtime.block_on(async move {
                    let mut shutdown_rx = shutdown_rx;
                    let shutdown = std::pin::pin!(async move {
                        let _ = shutdown_rx.changed().await;
                    });
                    let settings_url_for_setup = settings_url_for_worker.clone();
                    // 設定模式一律自動彈出設定頁視窗（原因已由 run_setup_mode
                    // 記錄到 log，頁面本身也會顯示設定錯誤摘要），不再跳
                    // MessageBoxW；建窗呼叫從獨立 thread 執行，避開
                    // WebviewWindowBuilder 在同步 event handler 內可能
                    // deadlock 的已知限制（見 tray::window 文件）。
                    let on_setup_mode = move |url: &str, _reason: &str| {
                        settings_url_for_setup.set(url.to_string());
                        tray::show_settings_window_or_report(&handle_for_setup_mode, url);
                    };
                    let on_settings_ready = move |url: &str| {
                        settings_url_for_worker.set(url.to_string());
                    };
                    supervise(worker_db_path, shutdown, &on_setup_mode, &on_settings_ready).await
                });
                if let Err(err) = &result {
                    let message = format!("telebrain 啟動失敗：{err:?}");
                    notify_failure(message);
                }
                let _ = worker_result_tx.send(result);
                let _ = exit_notify_tx.send(());
            });

            Ok(())
        })
        .build(tauri::generate_context!())?;

    tauri_app.run(|_app_handle, event| {
        if let tauri::RunEvent::ExitRequested { code, api, .. } = event
            && code.is_none()
        {
            // 標題列關閉應先 hide；若視窗仍被銷毀而觸發 ExitRequested，
            // tray 模式不該因此收工，只有明確呼叫 `AppHandle::exit()` 才算數。
            api.prevent_exit();
        }
    });

    Ok(())
}

fn hello(config: &Config) -> String {
    let agent = format!(
        "{}{}",
        config.brain.agent,
        config
            .brain
            .model
            .as_deref()
            .map(|m| format!("（{m}）"))
            .unwrap_or_default()
    );
    match config
        .brain
        .operator_salutation
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
    {
        Some(salutation) => format!("👋 Hi, {salutation}，I'm back。我目前使用：{agent}"),
        None => format!("👋 Hi, I'm back。我目前使用：{agent}"),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::Path;

    #[test]
    fn skip_bind_when_saved_port_matches_currently_bound() {
        assert!(should_skip_mcp_bind_probe(
            8765,
            Some((SETTINGS_BIND_HOST, 8765))
        ));
    }

    #[test]
    fn do_not_skip_bind_when_currently_bound_is_none() {
        assert!(!should_skip_mcp_bind_probe(8765, None));
    }

    #[test]
    fn do_not_skip_bind_when_saved_port_differs() {
        assert!(!should_skip_mcp_bind_probe(
            9000,
            Some((SETTINGS_BIND_HOST, 8765))
        ));
    }

    #[tokio::test]
    async fn apply_same_mcp_port_preflight_skips_self_bind() {
        let held = tokio::net::TcpListener::bind((SETTINGS_BIND_HOST, 0))
            .await
            .unwrap();
        let port = held.local_addr().unwrap().port();
        // 同 port 仍被本 process 佔用：跳過試綁應成功。
        probe_mcp_port_available(port, Some((SETTINGS_BIND_HOST, port)))
            .await
            .expect("same-port self-bind must be exempt");
    }

    #[tokio::test]
    async fn apply_different_occupied_mcp_port_still_fails() {
        let held = tokio::net::TcpListener::bind((SETTINGS_BIND_HOST, 0))
            .await
            .unwrap();
        let occupied = held.local_addr().unwrap().port();
        let currently_serving = occupied.wrapping_add(1).max(1024);
        // 目前聽 P、設定要 Q（被佔）：仍應失敗。
        let err = probe_mcp_port_available(occupied, Some((SETTINGS_BIND_HOST, currently_serving)))
            .await
            .expect_err("other occupied port must fail");
        assert!(
            err.contains(&occupied.to_string()) && err.contains("佔用"),
            "unexpected error: {err}"
        );
    }

    #[tokio::test]
    async fn setup_mode_none_still_probes_and_fails_when_occupied() {
        let held = tokio::net::TcpListener::bind((SETTINGS_BIND_HOST, 0))
            .await
            .unwrap();
        let port = held.local_addr().unwrap().port();
        let err = probe_mcp_port_available(port, None)
            .await
            .expect_err("setup mode must probe");
        assert!(err.contains("佔用"), "unexpected error: {err}");
    }

    #[test]
    fn hello_不含_bypass_警告() {
        let config = Config::first_run_template();
        let text = hello(&config);
        assert!(!text.contains("Bypass"));
        assert!(!text.contains("/bypass"));
    }

    #[test]
    fn hello_不含_agent_清單() {
        let config = Config::first_run_template();
        let text = hello(&config);
        assert!(!text.contains("可用 agent"));
        assert!(text.contains("我目前使用："));
        assert!(text.contains(&config.brain.agent));
    }

    #[test]
    fn hello_without_salutation() {
        let config = Config::first_run_template();
        assert!(config.brain.operator_salutation.is_none());
        let text = hello(&config);
        assert_eq!(
            text,
            format!("👋 Hi, I'm back。我目前使用：{}", config.brain.agent)
        );
        assert!(!text.contains("Hi, ，"));
    }

    #[test]
    fn hello_with_salutation() {
        let mut config = Config::first_run_template();
        config.brain.operator_salutation = Some("阿明".into());
        config.brain.model = Some("sonnet".into());
        let text = hello(&config);
        assert!(text.contains("阿明"), "應含稱呼：{text}");
        assert!(
            text.starts_with("👋 Hi, 阿明，I'm back。"),
            "應為有稱呼句式：{text}"
        );
        assert!(
            text.contains("我目前使用：claude-code（sonnet）"),
            "應含 agent／model：{text}"
        );
    }

    #[test]
    fn take_pending_apply_clears_flag_and_returns_previous_value() {
        let flag = AtomicBool::new(true);
        assert!(take_pending_apply(&flag));
        assert!(!flag.load(Ordering::SeqCst));

        let flag_false = AtomicBool::new(false);
        assert!(!take_pending_apply(&flag_false));
        assert!(!flag_false.load(Ordering::SeqCst));
    }

    #[test]
    fn restore_pending_apply_restores_true_when_previous_was_true() {
        let flag = AtomicBool::new(false);
        restore_pending_apply(&flag, true);
        assert!(flag.load(Ordering::SeqCst));
    }

    #[test]
    fn restore_pending_apply_does_not_overwrite_newly_saved_true_when_previous_was_false() {
        let flag = AtomicBool::new(true);
        restore_pending_apply(&flag, false);
        assert!(flag.load(Ordering::SeqCst));

        let flag_false = AtomicBool::new(false);
        restore_pending_apply(&flag_false, false);
        assert!(!flag_false.load(Ordering::SeqCst));
    }

    #[tokio::test]
    async fn bind_mcp_listener_port已佔用時錯誤訊息含port號() {
        let first = tokio::net::TcpListener::bind(("127.0.0.1", 0))
            .await
            .unwrap();
        let port = first.local_addr().unwrap().port();

        let err = bind_mcp_listener("127.0.0.1", port).await.unwrap_err();
        let message = err.to_string();
        assert!(
            message.contains(&port.to_string()),
            "錯誤訊息應含 port 號，實際：{message}"
        );
        assert!(message.contains("已被其他程式佔用"));
    }

    #[tokio::test]
    async fn release_mcp_on_error_錯誤返回後同_port_可立即重綁() {
        let listener = bind_mcp_listener("127.0.0.1", 0).await.unwrap();
        let port = listener.local_addr().unwrap().port();
        let handle = tokio::spawn(telebrain::mcp::server::serve_on(
            listener,
            axum::Router::new(),
        ));
        wait_for_mcp_port("127.0.0.1", port).await.unwrap();
        assert!(
            bind_mcp_listener("127.0.0.1", port).await.is_err(),
            "server 運行中 port 應被佔用"
        );

        let result: anyhow::Result<()> = Err(anyhow::anyhow!("後續步驟失敗"));
        let err = release_mcp_on_error(handle, result).await.unwrap_err();

        assert_eq!(err.to_string(), "後續步驟失敗");
        bind_mcp_listener("127.0.0.1", port)
            .await
            .expect("helper 返回後同一個 port 應可立即重綁");
    }

    #[tokio::test]
    async fn release_mcp_on_error_成功時交還_handle_且_server_持續運行() {
        let listener = bind_mcp_listener("127.0.0.1", 0).await.unwrap();
        let port = listener.local_addr().unwrap().port();
        let handle = tokio::spawn(telebrain::mcp::server::serve_on(
            listener,
            axum::Router::new(),
        ));
        wait_for_mcp_port("127.0.0.1", port).await.unwrap();

        let (value, handle) = release_mcp_on_error(handle, Ok(7)).await.unwrap();

        assert_eq!(value, 7);
        assert!(!handle.is_finished());
        assert!(bind_mcp_listener("127.0.0.1", port).await.is_err());
        handle.abort();
        let _ = handle.await;
    }

    /// 正常模式下設定路由 merge 進 MCP server 同一 router：設定頁不吃
    /// bearer（瀏覽器沒有 token），MCP 原有路由仍要 token。
    #[tokio::test]
    async fn 設定路由掛進mcp_server後不需token_原有路由仍要() {
        use axum::body::Body;
        use axum::http::{Request, StatusCode};
        use tower::ServiceExt;

        let dir =
            std::env::temp_dir().join(format!("telebrain-merge-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Store::connect(dir.join("t.db")).await.unwrap();
        let relay = Arc::new(ReplyRelay::new());
        let tools = Tools::new(
            Arc::new(UserDataStore::new(store.pool().clone())),
            vec!["claude-code".to_string()],
            "Asia/Taipei".to_string(),
            relay.clone(),
            None,
            -100,
            None,
            None,
            dir.clone(),
            None,
        );
        let mcp_router = telebrain::mcp::server::build_router(tools, relay, "tok");

        let db_path = dir.join("t.db");
        let pool = store.pool().clone();
        let settings = telebrain::settings::router(telebrain::settings::SettingsState {
            db_path: Arc::new(db_path),
            settings_pool: pool,
            bound_by_us: None,
            apply: apply_callback(tokio::sync::mpsc::channel(1).0),
            runtime: Arc::new(std::sync::Mutex::new(
                telebrain::settings::RuntimeStatus::running(),
            )),
            settings_pending_apply: Arc::new(AtomicBool::new(false)),
            started_at: std::time::Instant::now(),
            store: Some(Arc::new(store)),
            login_backend_factory: telebrain::settings::default_login_backend_factory(),
            pending_user_login: Arc::new(std::sync::Mutex::new(None)),
            recent_dialogs_provider: telebrain::settings::default_recent_dialogs_provider(),
            receive_health_provider: telebrain::settings::default_receive_health_provider(),
            inbox_actions: None,
            advice_discussion_handle: None,
            connector_suggester: None,
            events: telebrain::settings::EventHub::new(),
        });
        let merged = mcp_router.merge(settings);

        let page = merged
            .clone()
            .oneshot(
                Request::builder()
                    .uri("/settings")
                    .header(axum::http::header::HOST, "127.0.0.1")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(page.status(), StatusCode::OK, "設定頁不應要求 bearer token");

        let relay_resp = merged
            .oneshot(
                Request::builder()
                    .uri("/internal/reply-relay?chat_id=1")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(
            relay_resp.status(),
            StatusCode::UNAUTHORIZED,
            "MCP 原有路由仍應擋無 token 請求"
        );
    }

    #[test]
    fn settings_url_clone共享同一份狀態() {
        let state = SettingsUrl::default();
        assert_eq!(state.get(), None);

        let writer = state.clone();
        writer.set("http://127.0.0.1:9999/settings".to_string());

        assert_eq!(
            state.get(),
            Some("http://127.0.0.1:9999/settings".to_string())
        );
    }

    #[test]
    fn settings_url_後寫入的值覆蓋先前的值() {
        let state = SettingsUrl::default();
        state.set("http://127.0.0.1:1111/settings".to_string());
        state.set("http://127.0.0.1:2222/settings".to_string());
        assert_eq!(
            state.get(),
            Some("http://127.0.0.1:2222/settings".to_string())
        );
    }

    #[test]
    fn app_shell_url_組出正確格式() {
        assert_eq!(
            app_shell_url("127.0.0.1", 8765, "status"),
            "http://127.0.0.1:8765/?view=status"
        );
        assert_eq!(
            app_shell_url("127.0.0.1", 8765, "settings"),
            "http://127.0.0.1:8765/?view=settings"
        );
    }

    struct CwdTestCleanup(PathBuf);
    impl Drop for CwdTestCleanup {
        fn drop(&mut self) {
            if self.0.is_dir() {
                let _ = std::fs::remove_dir_all(&self.0);
            } else {
                let _ = std::fs::remove_file(&self.0);
            }
        }
    }

    #[test]
    fn resolve_data_dir_is_absolute_for_bare_db_filename() {
        let name = format!("tb-rel-db-{}.db", uuid::Uuid::new_v4());
        std::fs::write(&name, b"").unwrap();
        let _guard = CwdTestCleanup(PathBuf::from(&name));
        let data_dir = resolve_data_dir(Path::new(&name));
        assert!(
            data_dir.is_absolute(),
            "bare db filename must resolve to an absolute data_dir, got {}",
            data_dir.display()
        );
    }

    #[test]
    fn classifier_workdir_is_absolute_when_data_dir_is_relative() {
        let folder = format!("tb-clf-cwd-{}", uuid::Uuid::new_v4());
        std::fs::create_dir_all(&folder).unwrap();
        let _guard = CwdTestCleanup(PathBuf::from(&folder));
        let cwd = classifier_workdir(Path::new(&folder)).unwrap();
        assert!(
            Path::new(&cwd).is_absolute(),
            "classifier cwd must be absolute, got {cwd}"
        );
        assert!(Path::new(&cwd).ends_with("inbox-classifier"), "got {cwd}");
    }

    #[test]
    fn brain_workdir_is_absolute_for_bare_db_filename() {
        let name = format!("tb-rel-db-{}.db", uuid::Uuid::new_v4());
        std::fs::write(&name, b"").unwrap();
        let _guard = CwdTestCleanup(PathBuf::from(&name));
        let workdir = brain_workdir(Path::new(&name)).unwrap();
        assert!(
            Path::new(&workdir).is_absolute(),
            "brain cwd must be absolute, got {workdir}"
        );
    }

    #[test]
    fn tray模式無exit_code時仍prevent_exit且結束走exit() {
        let src = include_str!("main.rs");
        assert!(
            src.contains(&format!("{}::{}", "RunEvent", "ExitRequested")),
            "應處理 ExitRequested"
        );
        assert!(
            src.contains("code.is_none()"),
            "無 exit code 時不應結束 process"
        );
        assert!(
            src.contains(&format!("{}()", "prevent_exit")),
            "無 exit code 應 prevent_exit"
        );
        assert!(
            src.contains(&format!("{}.exit(0)", "app_handle")),
            "tray 結束仍應 exit(0)"
        );
    }

    use std::sync::Mutex;
    use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
    use std::time::Instant;

    use async_trait::async_trait;
    use futures::stream::BoxStream;
    use telebrain::agents::base::{
        AgentError, AgentResult, AgentSession, Finished, OpenSessionOptions,
    };
    use telebrain::brain::BrainOptions;
    use telebrain::chat::{ChatError, Choice};
    use telebrain::config::{AgentConfig, AgentProfileName, BrainConfig};
    use telebrain::sessions::SessionRegistry;

    struct TestChat {
        /// (conversation_id, thread_id, text)
        sent: Mutex<Vec<(String, Option<String>, String)>>,
    }

    impl TestChat {
        fn new() -> Self {
            Self {
                sent: Mutex::new(Vec::new()),
            }
        }
    }

    #[async_trait]
    impl ChatAdapter for TestChat {
        fn max_message_length(&self) -> usize {
            4096
        }
        async fn start(&self) -> Result<(), ChatError> {
            Ok(())
        }
        async fn stop(&self) -> Result<(), ChatError> {
            Ok(())
        }
        async fn preflight(&self, _: &str) -> Result<(), ChatError> {
            Ok(())
        }
        fn listen(&self) -> BoxStream<'static, IncomingMessage> {
            Box::pin(futures::stream::empty())
        }
        async fn send(
            &self,
            conversation_id: &str,
            text: &str,
            thread_id: Option<&str>,
            _: Option<&str>,
            _: MessageFormat,
        ) -> Result<String, ChatError> {
            self.sent.lock().unwrap().push((
                conversation_id.to_string(),
                thread_id.map(str::to_string),
                text.to_string(),
            ));
            Ok("ph-1".into())
        }
        async fn edit(&self, _: &str, _: &str, _: &str, _: MessageFormat) -> Result<(), ChatError> {
            Ok(())
        }
        async fn delete_message(&self, _: &str, _: &str) -> Result<(), ChatError> {
            Ok(())
        }
        async fn send_file(
            &self,
            _: &str,
            _: &str,
            _: Option<&str>,
            _: Option<&str>,
        ) -> Result<String, ChatError> {
            Ok("2".into())
        }
        async fn open_thread(&self, _: &str, _: &str) -> Result<String, ChatError> {
            Ok("t1".into())
        }
        async fn close_thread(&self, _: &str, _: &str) -> Result<(), ChatError> {
            Ok(())
        }
        async fn ask(
            &self,
            _: &str,
            _: &str,
            _: &[Choice],
            _: Option<&str>,
            _: f64,
        ) -> Result<Option<String>, ChatError> {
            Ok(None)
        }
    }

    struct TestSession {
        id: String,
        prompts: Arc<Mutex<Vec<String>>>,
        delay_on_slow: bool,
    }

    #[async_trait]
    impl AgentSession for TestSession {
        fn session_id(&self) -> &str {
            &self.id
        }
        async fn prompt(&self, text: &str) -> AgentResult<Finished> {
            if self.delay_on_slow && text.contains("SLOW") {
                tokio::time::sleep(Duration::from_millis(300)).await;
            }
            self.prompts.lock().unwrap().push(text.to_string());
            Ok(Finished {
                stop_reason: "end_turn".into(),
                total_tokens: None,
            })
        }
        async fn cancel(&self) -> AgentResult<()> {
            Ok(())
        }
        async fn close(&self) -> AgentResult<()> {
            Ok(())
        }
    }

    struct TestBackend {
        n: AtomicUsize,
        prompts: Arc<Mutex<Vec<String>>>,
        fail_open: AtomicBool,
        delay_on_slow: bool,
    }

    impl TestBackend {
        fn new() -> Self {
            Self {
                n: AtomicUsize::new(0),
                prompts: Arc::new(Mutex::new(Vec::new())),
                fail_open: AtomicBool::new(false),
                delay_on_slow: false,
            }
        }
    }

    #[async_trait]
    impl AgentBackend for TestBackend {
        async fn open_session(
            &self,
            _opts: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            if self.fail_open.load(Ordering::SeqCst) {
                return Err(AgentError::Other(anyhow::anyhow!("open boom")));
            }
            let n = self.n.fetch_add(1, Ordering::SeqCst) + 1;
            Ok(Box::new(TestSession {
                id: format!("sess-{n}"),
                prompts: self.prompts.clone(),
                delay_on_slow: self.delay_on_slow,
            }))
        }
        async fn resume_session(
            &self,
            session_id: &str,
            _opts: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            Ok(Box::new(TestSession {
                id: session_id.to_string(),
                prompts: self.prompts.clone(),
                delay_on_slow: self.delay_on_slow,
            }))
        }
        async fn aclose(&self) {}
    }

    fn test_agent_cfg() -> AgentConfig {
        AgentConfig {
            command: "fake".into(),
            args: Some(vec![]),
            model: None,
            effort: None,
            good_at: "test".into(),
            enabled: true,
            profile: AgentProfileName::ClaudeCode,
        }
    }

    async fn test_brain_and_chat(
        backend: Arc<TestBackend>,
        chat: Arc<TestChat>,
    ) -> (Arc<Brain>, Config) {
        let dir =
            std::env::temp_dir().join(format!("telebrain-concurrent-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Arc::new(Store::connect(dir.join("t.db")).await.unwrap());
        let mut catalog = HashMap::new();
        catalog.insert("claude-code".into(), test_agent_cfg());
        let backend_for_builder = backend.clone();
        let brain = Arc::new(Brain::new(BrainOptions {
            backend: backend.clone(),
            chat: chat.clone(),
            store,
            config: BrainConfig {
                agent: "claude-code".into(),
                model: None,
                effort: None,
                briefing: None,
                operator_salutation: None,
                session_reset_after_hours: 6,
                doc_download_retention_hours: 168,
            },
            group_id: -100,
            home_thread_id: None,
            mcp: None,
            workdir: dir.join("empty").to_string_lossy().into(),
            agent_catalog: catalog,
            registry: Arc::new(SessionRegistry::new()),
            agent_name: "claude-code".into(),
            backends: HashMap::new(),
            session_backend_builder: Arc::new(move |_cfg: &AgentConfig| {
                Ok(backend_for_builder.clone() as Arc<dyn AgentBackend>)
            }),
            fetch: None,
        }));
        (brain, Config::first_run_template())
    }

    fn sample_msg(chat_id: &str, text: &str, thread_id: Option<&str>) -> IncomingMessage {
        IncomingMessage {
            conversation_id: chat_id.into(),
            message_id: "1".into(),
            sender_id: "1".into(),
            text: text.into(),
            thread_id: thread_id.map(str::to_string),
            reply_to_message_id: None,
            mentioned: false,
            is_group: false,
            attachment: None,
        }
    }

    #[tokio::test]
    async fn handle_routed_message_ok_calls_brain_handle() {
        let backend = Arc::new(TestBackend::new());
        let chat = Arc::new(TestChat::new());
        let (brain, config) = test_brain_and_chat(backend.clone(), chat.clone()).await;
        let msg = sample_msg("42", "hello concurrent", None);
        handle_routed_message(brain, chat.clone(), config, msg).await;
        let prompts = backend.prompts.lock().unwrap().clone();
        assert!(
            prompts.iter().any(|p| p.contains("hello concurrent")),
            "brain.handle 應把訊息餵進 session：{prompts:?}"
        );
    }

    #[tokio::test]
    async fn handle_routed_message_error_replies_to_chat_and_thread() {
        let backend = Arc::new(TestBackend::new());
        backend.fail_open.store(true, Ordering::SeqCst);
        let chat = Arc::new(TestChat::new());
        let (brain, config) = test_brain_and_chat(backend, chat.clone()).await;
        let msg = sample_msg("99", "will fail", Some("topic-7"));
        handle_routed_message(brain, chat.clone(), config, msg).await;
        let sent = chat.sent.lock().unwrap().clone();
        assert!(
            sent.iter().any(|(cid, tid, text)| {
                cid == "99"
                    && tid.as_deref() == Some("topic-7")
                    && text.contains("處理這則訊息時出錯")
            }),
            "錯誤應回覆到正確 chat/thread：{sent:?}"
        );
    }

    #[tokio::test]
    async fn handle_routed_message_parallel_slow_does_not_block_fast() {
        let backend = Arc::new(TestBackend {
            n: AtomicUsize::new(0),
            prompts: Arc::new(Mutex::new(Vec::new())),
            fail_open: AtomicBool::new(false),
            delay_on_slow: true,
        });
        let chat = Arc::new(TestChat::new());
        let (brain, config) = test_brain_and_chat(backend.clone(), chat.clone()).await;

        let start = Instant::now();
        let slow = {
            let brain = brain.clone();
            let chat: Arc<dyn ChatAdapter> = chat.clone();
            let config = config.clone();
            tokio::spawn(async move {
                handle_routed_message(brain, chat, config, sample_msg("1", "SLOW", None)).await;
            })
        };
        let fast = {
            let brain = brain.clone();
            let chat: Arc<dyn ChatAdapter> = chat.clone();
            let config = config.clone();
            tokio::spawn(async move {
                handle_routed_message(brain, chat, config, sample_msg("2", "FAST", None)).await;
            })
        };
        fast.await.unwrap();
        let fast_elapsed = start.elapsed();
        assert!(
            fast_elapsed < Duration::from_millis(200),
            "FAST 不應被 SLOW 的 300ms delay 擋住，實際 {fast_elapsed:?}"
        );
        slow.await.unwrap();
        let prompts = backend.prompts.lock().unwrap().clone();
        assert!(prompts.iter().any(|p| p.contains("FAST")));
        assert!(prompts.iter().any(|p| p.contains("SLOW")));
    }

    #[tokio::test]
    async fn join_set_panic_returns_err_without_dropping_other_tasks() {
        let mut set = tokio::task::JoinSet::new();
        set.spawn(async {
            panic!("intentional session task panic");
        });
        set.spawn(async {
            tokio::time::sleep(Duration::from_millis(30)).await;
        });
        let mut saw_err = false;
        let mut saw_ok = false;
        while let Some(res) = set.join_next().await {
            match res {
                Ok(()) => saw_ok = true,
                Err(_) => saw_err = true,
            }
        }
        assert!(saw_err, "panic task 應讓 join_next 回 Err");
        assert!(saw_ok, "其餘 task 仍應被 JoinSet 追蹤並完成");
        assert!(set.is_empty());
    }

    #[tokio::test]
    async fn drain_session_tasks_returns_when_tasks_finish_early() {
        let mut set = tokio::task::JoinSet::new();
        set.spawn(async {
            tokio::time::sleep(Duration::from_millis(40)).await;
        });
        let start = Instant::now();
        drain_session_tasks(&mut set, Duration::from_secs(5)).await;
        let elapsed = start.elapsed();
        assert!(
            elapsed < Duration::from_millis(500),
            "應在 task 完成後立刻返回，不多等滿逾時：{elapsed:?}"
        );
        assert!(set.is_empty());
    }

    #[tokio::test]
    async fn drain_session_tasks_times_out_without_waiting_forever() {
        let mut set = tokio::task::JoinSet::new();
        set.spawn(async {
            std::future::pending::<()>().await;
        });
        let start = Instant::now();
        drain_session_tasks(&mut set, Duration::from_millis(80)).await;
        let elapsed = start.elapsed();
        assert!(
            elapsed >= Duration::from_millis(80),
            "應等到逾時：{elapsed:?}"
        );
        assert!(
            elapsed < Duration::from_millis(500),
            "逾時後應準時返回：{elapsed:?}"
        );
        assert!(set.is_empty(), "逾時後 detach_all，JoinSet 應清空");
    }
}
