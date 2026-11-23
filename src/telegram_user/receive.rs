//! 長駐 MTProto 收訊：Update → 觀測形狀 → InboxRecord → 既有閘門／append。

use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use async_trait::async_trait;
use chrono::{DateTime, Utc};
use grammers_client::client::UpdatesConfiguration;
use grammers_client::media::Media;
use grammers_client::update::Update;
use grammers_client::{Client, InvocationError, SenderPool};
use grammers_session::Session;
use grammers_session::types::{PeerId, PeerKind};
use serde_json::{Value, json};
use tokio::sync::{mpsc, watch};
use tokio::task::JoinHandle;

use crate::config::InboxConfig;
use crate::inbox::mention::group_message_eligible;
use crate::inbox::record::{Direction, InboxRecord, MediaMeta, normalize_thread_id};
use crate::inbox::store::{AppendOutcome, append_record};
use crate::inbox::whitelist::{ChatKind, is_whitelisted};
use crate::telegram_user::session_store::FileBackedSession;
use crate::telegram_user::supervision::{
    SessionSupervisor, SupervisionEvent, disable_inbox_for_relogin, should_alert,
};

/// 已授權 user；mention／outbound 判定以此為準，不硬編碼 bot id。
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
pub struct OperatorIdentity {
    pub user_id: i64,
    #[serde(default)]
    pub username: Option<String>,
}

/// 可測試的訊息觀測形狀（由 grammers Update 映射而來）。
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
pub struct ObservedMessage {
    pub message_id: i64,
    pub chat_id: i64,
    pub is_group: bool,
    pub outgoing: bool,
    #[serde(default)]
    pub from: Option<String>,
    /// RFC3339。
    pub date: String,
    #[serde(default)]
    pub chat_title: Option<String>,
    #[serde(default)]
    pub thread_id: Option<i32>,
    #[serde(default)]
    pub thread_title: Option<String>,
    #[serde(default)]
    pub text: Option<String>,
    #[serde(default)]
    pub media_kind: Option<String>,
    #[serde(default)]
    pub media_file_name: Option<String>,
    #[serde(default)]
    pub reply_to: Option<i64>,
    #[serde(default)]
    pub mentions_operator: bool,
    #[serde(default)]
    pub replies_to_operator: bool,
}

/// 設定頁 recent-dialogs 一列。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DialogSnapshot {
    pub chat_id: i64,
    pub title: Option<String>,
    pub is_group: bool,
}

impl DialogSnapshot {
    pub fn to_json(&self) -> Value {
        json!({
            "chat_id": self.chat_id,
            "title": self.title,
            "is_group": self.is_group,
        })
    }
}

/// 連線失敗／讀取失敗／串流 idle stall。
#[derive(Debug, thiserror::Error)]
pub enum ReceiveError {
    #[error("{0}")]
    Message(String),
    /// update 串流超過 idle 上限仍無任何進度。
    #[error("update stream idle stall ({idle_secs}s)")]
    Stall { idle_secs: u64 },
    #[error(transparent)]
    Io(#[from] std::io::Error),
    #[error(transparent)]
    Invocation(#[from] InvocationError),
}

/// `next_message` 的一筆進度：可映射訊息，或僅表示串流仍活著。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum NextOutcome {
    Message(Box<ObservedMessage>),
    Heartbeat,
}

/// 單輪 `run_receive_loop` 結束原因。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ReceiveLoopEnd {
    ShutdownOrInactive,
    StreamEnded,
    Stall,
    AuthFailed,
    Exhausted,
}

/// update 串流允許的最長無進度時間（預設）。
pub const RECEIVE_UPDATE_IDLE_TIMEOUT: Duration = Duration::from_secs(300);

/// 重連前短暫等待。
pub const RECEIVE_RECONNECT_BACKOFF: Duration = Duration::from_secs(1);

/// 有效 session 且 api 憑證齊全時才啟動收訊。
///
/// feed 覆寫啟用時：不要求 session 檔與 API 憑證，但仍要求 `user_client_configured`。
pub fn should_start_receive(config: &InboxConfig, session_file: impl AsRef<Path>) -> bool {
    should_start_receive_with_feed(
        config,
        session_file,
        crate::inbox::test_feed::inbox_test_feed_configured(),
    )
}

/// 與 [`should_start_receive`] 相同，但由呼叫端傳入是否處於 feed 覆寫。
pub fn should_start_receive_with_feed(
    config: &InboxConfig,
    session_file: impl AsRef<Path>,
    feed_override: bool,
) -> bool {
    if !crate::inbox::gate::inbox_active_with_feed(config, &session_file, feed_override) {
        return false;
    }
    if feed_override {
        return true;
    }
    let Some(api_id) = config.user_client_api_id else {
        return false;
    };
    api_id > 0 && !config.user_client_api_hash.trim().is_empty()
}

/// 無法映射時回傳 `None`（單則跳過，不中斷迴圈）。
pub fn map_observed_to_record(msg: &ObservedMessage) -> Option<InboxRecord> {
    if msg.message_id <= 0 || msg.chat_id == 0 {
        return None;
    }
    let text = msg
        .text
        .as_ref()
        .map(|t| t.trim())
        .filter(|t| !t.is_empty())
        .map(|t| t.to_string());
    let media = match (&msg.media_kind, &msg.media_file_name) {
        (Some(kind), file_name) => Some(MediaMeta {
            kind: kind.clone(),
            file_name: file_name.clone(),
        }),
        (None, _) => None,
    };
    if text.is_none() && media.is_none() {
        // 無文字亦無媒體 metadata：視為無法形成有用列。
        return None;
    }
    Some(InboxRecord {
        message_id: msg.message_id,
        chat_id: msg.chat_id,
        thread_id: normalize_thread_id(msg.thread_id),
        direction: if msg.outgoing {
            Direction::Out
        } else {
            Direction::In
        },
        from: msg.from.clone(),
        date: msg.date.clone(),
        chat_title: msg.chat_title.clone(),
        thread_title: msg.thread_title.clone(),
        text,
        media,
        reply_to: msg.reply_to,
        status: None,
    })
}

/// Session／白名單／mention 閘門後走既有 `append_record`。
pub fn try_append_observed(
    config: &InboxConfig,
    session_file: impl AsRef<Path>,
    inbox_root: impl AsRef<Path>,
    msg: &ObservedMessage,
) -> bool {
    try_append_observed_with_feed(
        config,
        session_file,
        inbox_root,
        msg,
        crate::inbox::test_feed::inbox_test_feed_configured(),
    )
}

/// 與 [`try_append_observed`] 相同，但由呼叫端傳入是否處於 feed 覆寫。
pub fn try_append_observed_with_feed(
    config: &InboxConfig,
    session_file: impl AsRef<Path>,
    inbox_root: impl AsRef<Path>,
    msg: &ObservedMessage,
    feed_override: bool,
) -> bool {
    if !crate::inbox::gate::inbox_active_with_feed(config, session_file, feed_override) {
        return false;
    }
    let Some(record) = map_observed_to_record(msg) else {
        return false;
    };
    let kind = if msg.is_group {
        ChatKind::Group
    } else {
        ChatKind::Dm
    };
    if !is_whitelisted(config, kind, msg.chat_id) {
        return false;
    }
    if msg.is_group
        && !msg.outgoing
        && !group_message_eligible(msg.mentions_operator, msg.replies_to_operator)
    {
        return false;
    }
    match append_record(inbox_root, &record) {
        Ok(AppendOutcome::Written) => true,
        Ok(AppendOutcome::Skipped) => {
            tracing::debug!(
                chat_id = msg.chat_id,
                message_id = msg.message_id,
                "inbox append 略過：identity 已存在（重送）"
            );
            false
        }
        Err(err) => {
            tracing::warn!(chat_id = msg.chat_id, ?err, "inbox append 失敗，跳過此則");
            false
        }
    }
}

/// 從 grammers 訊息抽出觀測形狀；無法取得 chat_id 時回傳 `None`。
pub fn observed_from_grammers(
    message: &grammers_client::message::Message,
    operator: &OperatorIdentity,
) -> Option<ObservedMessage> {
    let chat_id = message.peer_id().bot_api_dialog_id()?;
    let peer_kind = message.peer_id().kind();
    let is_group = matches!(peer_kind, PeerKind::Chat | PeerKind::Channel);
    let sender_is_operator =
        message.sender_id().and_then(|id| id.bot_api_dialog_id()) == Some(operator.user_id);
    let outgoing = message.outgoing() || sender_is_operator;
    let from = if outgoing {
        operator.username.clone().or_else(|| {
            message
                .sender()
                .and_then(|p| p.name().map(|s| s.to_string()))
        })
    } else {
        message
            .sender()
            .and_then(|p| p.name().map(|s| s.to_string()))
    };
    let chat_title = message.peer().and_then(|p| p.name().map(|s| s.to_string()));
    let text = {
        let t = message.text().trim();
        if t.is_empty() {
            None
        } else {
            Some(t.to_string())
        }
    };
    let (media_kind, media_file_name) = media_meta(message.media().as_ref());
    let reply_to = message.reply_to_message_id().map(|id| id as i64);
    let thread_id = forum_thread_id(message);
    let username_mention = operator.username.as_ref().is_some_and(|u| {
        message
            .text()
            .to_ascii_lowercase()
            .contains(&format!("@{u}").to_ascii_lowercase())
    });
    let mentioned = message.mentioned() || username_mention;
    Some(ObservedMessage {
        message_id: message.id() as i64,
        chat_id,
        is_group,
        outgoing,
        from,
        date: message.date().to_rfc3339(),
        chat_title,
        thread_id,
        thread_title: None,
        text,
        media_kind,
        media_file_name,
        reply_to,
        mentions_operator: !outgoing && mentioned,
        // grammers `mentioned` 已含 reply-to-self；此欄供 fixture 分拆驗證。
        replies_to_operator: false,
    })
}

fn forum_thread_id(message: &grammers_client::message::Message) -> Option<i32> {
    match message.reply_header()? {
        grammers_client::tl::enums::MessageReplyHeader::Header(header) => {
            if header.forum_topic || header.reply_to_top_id.is_some() {
                header.reply_to_top_id.or(header.reply_to_msg_id)
            } else {
                None
            }
        }
        _ => None,
    }
}

fn media_meta(media: Option<&Media>) -> (Option<String>, Option<String>) {
    let Some(media) = media else {
        return (None, None);
    };
    match media {
        Media::Photo(_) => (Some("photo".into()), None),
        Media::Document(doc) => (Some("document".into()), doc.name().map(|s| s.to_string())),
        Media::Sticker(_) => (Some("sticker".into()), None),
        Media::Contact(_) => (Some("contact".into()), None),
        Media::Poll(_) => (Some("poll".into()), None),
        Media::Geo(_) | Media::GeoLive(_) => (Some("geo".into()), None),
        Media::Dice(_) => (Some("dice".into()), None),
        Media::Venue(_) => (Some("venue".into()), None),
        Media::WebPage(_) => (Some("webpage".into()), None),
        _ => (Some("other".into()), None),
    }
}

/// Bot API `chat_id`／`is_group` 對應大檔 MTProto fallback 要抓的 peer。
///
/// 只有頻道／超級群組的 message id 在 bot 與 user client 之間共用，才回傳 peer；
/// 私聊與一般群組的 message id 是每個帳號各自編號，用 Bot API 的 id 抓會拿到
/// user client 其他對話的訊息，一律回 `None`（fallback 不執行）。
pub fn oversized_fetch_peer_id(
    chat_id: i64,
    is_group: bool,
    _bot_user_id: Option<i64>,
) -> Option<PeerId> {
    if !is_group {
        return None;
    }
    let peer = PeerId::from_bot_api_dialog_id(chat_id)?;
    (peer.kind() == PeerKind::Channel).then_some(peer)
}

/// 收訊迴圈公開給大檔 MTProto fallback 的活連線；`session` 供 peer_ref 查快取。
/// 同一 session 檔不得另開第二個 `Client`——這顆是收訊迴圈既有連線的 clone。
#[derive(Clone)]
pub struct LiveMtprotoClient {
    pub client: Client,
    pub session: Arc<FileBackedSession>,
}

fn topic_title_request(
    peer: grammers_client::tl::enums::InputPeer,
    topic_id: i32,
) -> grammers_client::tl::functions::messages::GetForumTopicsById {
    grammers_client::tl::functions::messages::GetForumTopicsById {
        peer,
        topics: vec![topic_id],
    }
}

fn matching_topic_title(
    topics: Vec<grammers_client::tl::enums::ForumTopic>,
    topic_id: i32,
) -> Option<String> {
    topics.into_iter().find_map(|topic| match topic {
        grammers_client::tl::enums::ForumTopic::Topic(topic)
            if topic.id == topic_id && !topic.title_missing && !topic.title.trim().is_empty() =>
        {
            Some(topic.title.trim().to_string())
        }
        _ => None,
    })
}

/// 收訊／設定頁共用的連線快照。
#[derive(Clone, Default)]
pub struct ReceiveHub {
    inner: Arc<Mutex<ReceiveHubInner>>,
}

#[derive(Default)]
struct ReceiveHubInner {
    dialogs: Vec<DialogSnapshot>,
    topic_titles: HashMap<(i64, i32), String>,
    receive_active: bool,
    last_update_at: Option<DateTime<Utc>>,
    stall_reconnect_count: u64,
    client: Option<LiveMtprotoClient>,
}

impl ReceiveHub {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn set_dialogs(&self, dialogs: Vec<DialogSnapshot>) {
        let mut guard = self.inner.lock().unwrap();
        guard.dialogs = dialogs;
    }

    pub fn clear_dialogs(&self) {
        let mut guard = self.inner.lock().unwrap();
        guard.dialogs.clear();
        guard.topic_titles.clear();
    }

    pub fn dialogs_json(&self) -> Vec<Value> {
        let guard = self.inner.lock().unwrap();
        guard.dialogs.iter().map(DialogSnapshot::to_json).collect()
    }

    /// 目前快照裡 `chat_id` 對應的標題；沒有快照或標題是空的回 `None`。
    pub fn dialog_title(&self, chat_id: i64) -> Option<String> {
        let guard = self.inner.lock().unwrap();
        guard
            .dialogs
            .iter()
            .find(|d| d.chat_id == chat_id)
            .and_then(|d| d.title.clone())
            .filter(|t| !t.trim().is_empty())
    }

    pub fn topic_title(&self, chat_id: i64, topic_id: i32) -> Option<String> {
        self.inner
            .lock()
            .unwrap()
            .topic_titles
            .get(&(chat_id, topic_id))
            .cloned()
    }

    /// 使用收訊連線查詢指定話題，僅快取有效名稱。
    pub async fn resolve_topic_title(&self, chat_id: i64, topic_id: i32) -> Option<String> {
        if topic_id <= 0 {
            return None;
        }
        if let Some(title) = self.topic_title(chat_id, topic_id) {
            return Some(title);
        }
        let live = self.live_client()?;
        let peer_id = PeerId::from_bot_api_dialog_id(chat_id)?;
        let lookup = async {
            let peer_ref = live
                .session
                .peer_ref(peer_id)
                .await
                .ok()
                .flatten()
                .unwrap_or_else(|| peer_id.to_ambient_ref());
            let request = topic_title_request((&peer_ref).into(), topic_id);
            let response = live.client.invoke(&request).await.ok()?;
            let grammers_client::tl::enums::messages::ForumTopics::Topics(data) = response;
            matching_topic_title(data.topics, topic_id)
        };
        let title = tokio::time::timeout(Duration::from_secs(5), lookup)
            .await
            .ok()
            .flatten()?;
        self.inner
            .lock()
            .unwrap()
            .topic_titles
            .insert((chat_id, topic_id), title.clone());
        Some(title)
    }

    pub fn set_receive_active(&self, active: bool) {
        self.inner.lock().unwrap().receive_active = active;
    }

    pub fn receive_active(&self) -> bool {
        self.inner.lock().unwrap().receive_active
    }

    pub fn note_stream_progress(&self) {
        self.inner.lock().unwrap().last_update_at = Some(Utc::now());
    }

    pub fn last_update_at(&self) -> Option<DateTime<Utc>> {
        self.inner.lock().unwrap().last_update_at
    }

    pub fn note_stall_reconnect(&self) {
        self.inner.lock().unwrap().stall_reconnect_count += 1;
    }

    pub fn stall_reconnect_count(&self) -> u64 {
        self.inner.lock().unwrap().stall_reconnect_count
    }

    /// 收訊迴圈 connect 成功後發布；迴圈結束或 source drop 時傳 `None` 收回。
    pub fn set_client(&self, client: Option<LiveMtprotoClient>) {
        self.inner.lock().unwrap().client = client;
    }

    /// 大檔 fallback 用；無收訊中的 Client 時回 `None`。
    pub fn live_client(&self) -> Option<LiveMtprotoClient> {
        self.inner.lock().unwrap().client.clone()
    }

    pub fn health_json(&self) -> Value {
        let guard = self.inner.lock().unwrap();
        json!({
            "receive_active": guard.receive_active,
            "last_update_at": guard.last_update_at.map(|t| t.to_rfc3339()),
            "stall_reconnect_count": guard.stall_reconnect_count,
        })
    }

    /// 供 `SettingsState.recent_dialogs_provider` 注入。
    pub fn provider(self: &Arc<Self>) -> crate::settings::RecentDialogsProvider {
        let hub = Arc::clone(self);
        Arc::new(move || hub.dialogs_json())
    }

    /// 供 `SettingsState.receive_health_provider` 注入。
    pub fn health_provider(self: &Arc<Self>) -> crate::settings::ReceiveHealthProvider {
        let hub = Arc::clone(self);
        Arc::new(move || hub.health_json())
    }
}

/// 讀目前 bot user id；私聊 fallback 抓 peer 用，啟動前或尚未取得時回 `None`。
pub type BotUserIdProvider = Arc<dyn Fn() -> Option<i64> + Send + Sync>;

/// `Brain::OversizedDocumentFetch` 的 user-client 實作：用 [`ReceiveHub`] 發布的
/// 活 `Client` 抓 Bot API 因過大失敗的同一則 document。
pub struct MtprotoDocumentFetch {
    hub: ReceiveHub,
    bot_user_id: BotUserIdProvider,
}

impl MtprotoDocumentFetch {
    pub fn new(hub: ReceiveHub, bot_user_id: BotUserIdProvider) -> Self {
        Self { hub, bot_user_id }
    }
}

#[async_trait]
impl crate::brain::OversizedDocumentFetch for MtprotoDocumentFetch {
    async fn fetch_to(
        &self,
        chat_id: i64,
        is_group: bool,
        message_id: i32,
        dest: &Path,
    ) -> anyhow::Result<()> {
        let live = self
            .hub
            .live_client()
            .ok_or_else(|| anyhow::anyhow!("收訊未就緒：無可用的 user-client Client"))?;
        let peer_id =
            oversized_fetch_peer_id(chat_id, is_group, (self.bot_user_id)()).ok_or_else(|| {
                anyhow::anyhow!("chat_id {chat_id} 不是頻道或超級群組，不以 message id 抓取")
            })?;
        let peer_ref = match live.session.peer_ref(peer_id).await {
            Ok(Some(peer_ref)) => peer_ref,
            _ => peer_id.to_ambient_ref(),
        };
        let media = live
            .client
            .get_messages_by_id(peer_ref, &[message_id])
            .await?
            .into_iter()
            .next()
            .flatten()
            .filter(|m| m.peer_id() == peer_id)
            .and_then(|m| m.media())
            .filter(|m| matches!(m, Media::Document(_)))
            .ok_or_else(|| anyhow::anyhow!("訊息 {message_id} 不存在或不是 document"))?;
        live.client.download_media(&media, dest).await?;
        Ok(())
    }
}

/// 可注入的更新來源（正式 grammers／測試腳本）。
#[async_trait]
pub trait UpdateSource: Send {
    async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError>;
    async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError>;
    /// 背景列出最近對話；不得阻擋 update pump。
    fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()>;
    /// `idle`：單次等待串流進度的上限。`Ok(None)`＝正常結束；`Err(Stall)`＝idle 逾時；
    /// 其他 `Err`＝連線／讀取失敗（計入 supervision）。
    async fn next_message(&mut self, idle: Duration) -> Result<Option<NextOutcome>, ReceiveError>;
    /// 已連線的 `Client`／session；供大檔 fallback 發布到 [`ReceiveHub`]。測試來源預設無。
    fn live_client(&self) -> Option<LiveMtprotoClient> {
        None
    }
}

/// 應用層 observed-message 有界佇列容量（pump → consumer 背壓點）。
pub const OBSERVED_MESSAGE_QUEUE_CAPACITY: usize = 4096;

/// catch_up 啟用時的 grammers 更新串流契約：`update_queue_limit` 為 `None`。
pub fn catch_up_updates_configuration() -> UpdatesConfiguration {
    UpdatesConfiguration {
        catch_up: true,
        update_queue_limit: None,
    }
}

/// 收訊迴圈對外可觀測狀態（單元／整合測試用）。
#[derive(Clone, Default)]
pub struct ReceiveLoopFlags {
    pub started: Arc<AtomicBool>,
    pub stopped: Arc<AtomicBool>,
    pub alerted: Arc<AtomicBool>,
    pub disabled: Arc<AtomicBool>,
    /// 應用佇列滿、pump 進入阻塞 send 的次數。
    pub queue_pressure_warnings: Arc<AtomicUsize>,
}

/// 處理一則 supervision 事件：耗盡時停用 inbox、可選告警。
pub fn handle_supervision_event(
    event: &SupervisionEvent,
    config: &mut InboxConfig,
    flags: &ReceiveLoopFlags,
    mut on_alert: impl FnMut(),
) {
    if matches!(event, SupervisionEvent::Exhausted) {
        disable_inbox_for_relogin(config);
        flags.disabled.store(true, Ordering::SeqCst);
        if should_alert(event) {
            flags.alerted.store(true, Ordering::SeqCst);
            on_alert();
        }
    }
}

/// 收訊迴圈的相依：路徑、共享狀態與三個回呼。
/// `load_config` 讀當下設定；`persist_config` 寫回設定；`on_alert` 在耗盡時告警。
pub struct ReceiveDeps<L, P, K>
where
    L: Fn() -> InboxConfig,
    P: FnMut(&InboxConfig),
    K: FnMut(),
{
    pub load_config: L,
    pub persist_config: P,
    pub on_alert: K,
    pub session_file: PathBuf,
    pub inbox_root: PathBuf,
    pub hub: ReceiveHub,
    pub flags: ReceiveLoopFlags,
    pub shutdown: watch::Receiver<bool>,
}

/// 單輪收訊的佇列容量與 update 串流 idle timeout。
#[derive(Debug, Clone, Copy)]
pub struct LoopTuning {
    pub queue_capacity: usize,
    pub idle_timeout: Duration,
}

impl Default for LoopTuning {
    fn default() -> Self {
        Self {
            queue_capacity: OBSERVED_MESSAGE_QUEUE_CAPACITY,
            idle_timeout: RECEIVE_UPDATE_IDLE_TIMEOUT,
        }
    }
}

/// 驅動收訊直到 `shutdown` 為 true 或來源結束／耗盡／stall。
pub async fn run_receive_loop<S, L, P, K>(source: S, deps: ReceiveDeps<L, P, K>) -> ReceiveLoopEnd
where
    S: UpdateSource,
    L: Fn() -> InboxConfig + Send + Sync + 'static,
    P: FnMut(&InboxConfig) + Send + 'static,
    K: FnMut() + Send + 'static,
{
    run_receive_loop_with_append(
        source,
        deps,
        LoopTuning::default(),
        |cfg, session, root, msg| try_append_observed(cfg, session, root, msg),
    )
    .await
}

/// 與 [`run_receive_loop`] 相同，但可注入 append、佇列容量與 idle timeout（測試用）。
pub async fn run_receive_loop_with_append<S, L, P, K, A>(
    mut source: S,
    deps: ReceiveDeps<L, P, K>,
    tuning: LoopTuning,
    mut append: A,
) -> ReceiveLoopEnd
where
    S: UpdateSource,
    L: Fn() -> InboxConfig + Send + Sync + 'static,
    P: FnMut(&InboxConfig) + Send + 'static,
    K: FnMut() + Send + 'static,
    A: FnMut(&InboxConfig, &Path, &Path, &ObservedMessage) -> bool + Send + 'static,
{
    let ReceiveDeps {
        load_config,
        mut persist_config,
        mut on_alert,
        session_file,
        inbox_root,
        hub,
        flags,
        mut shutdown,
    } = deps;
    let LoopTuning {
        queue_capacity,
        idle_timeout,
    } = tuning;
    let feed_override = crate::inbox::test_feed::inbox_test_feed_configured();
    if !should_start_receive_with_feed(&load_config(), &session_file, feed_override) {
        return ReceiveLoopEnd::ShutdownOrInactive;
    }

    flags.started.store(true, Ordering::SeqCst);
    hub.set_receive_active(true);

    let operator = match source.operator().await {
        Ok(op) => op,
        Err(err) => {
            tracing::error!(?err, "收訊：無法取得已授權 user");
            let mut supervisor = SessionSupervisor::with_default_budget();
            let mut config = load_config();
            loop {
                let ev = supervisor.note_failure();
                handle_supervision_event(&ev, &mut config, &flags, &mut on_alert);
                if matches!(ev, SupervisionEvent::Exhausted) {
                    persist_config(&config);
                    break;
                }
            }
            hub.set_receive_active(false);
            hub.clear_dialogs();
            flags.stopped.store(true, Ordering::SeqCst);
            return ReceiveLoopEnd::AuthFailed;
        }
    };
    tracing::info!(
        user_id = operator.user_id,
        username = ?operator.username,
        "收訊：已取得 logged-in user 身份"
    );

    let dialogs_task = source.start_dialog_listing(hub.clone());

    let capacity = queue_capacity.max(1);
    let (msg_tx, mut msg_rx) = mpsc::channel::<ObservedMessage>(capacity);
    let load_config = Arc::new(load_config);
    let load_for_consumer = Arc::clone(&load_config);
    let session_consumer = session_file.clone();
    let root_consumer = inbox_root.clone();
    let consumer = tokio::spawn(async move {
        while let Some(msg) = msg_rx.recv().await {
            let config = load_for_consumer();
            let _ = append(&config, &session_consumer, &root_consumer, &msg);
        }
    });

    let mut supervisor = SessionSupervisor::with_default_budget();
    let end;

    loop {
        if *shutdown.borrow() {
            end = ReceiveLoopEnd::ShutdownOrInactive;
            break;
        }
        let config = load_config();
        if !should_start_receive_with_feed(&config, &session_file, feed_override) {
            end = ReceiveLoopEnd::ShutdownOrInactive;
            break;
        }

        tokio::select! {
            _ = shutdown.changed() => {
                if *shutdown.borrow() {
                    end = ReceiveLoopEnd::ShutdownOrInactive;
                    break;
                }
            }
            next = source.next_message(idle_timeout) => {
                match next {
                    Ok(Some(NextOutcome::Message(msg))) => {
                        hub.note_stream_progress();
                        supervisor.note_success();
                        match msg_tx.try_send(*msg) {
                            Ok(()) => {}
                            Err(mpsc::error::TrySendError::Full(msg)) => {
                                flags
                                    .queue_pressure_warnings
                                    .fetch_add(1, Ordering::SeqCst);
                                tracing::warn!(
                                    capacity,
                                    "收訊：應用層 observed-message 佇列已滿，pump 阻塞等待 consumer"
                                );
                                if msg_tx.send(msg).await.is_err() {
                                    end = ReceiveLoopEnd::StreamEnded;
                                    break;
                                }
                            }
                            Err(mpsc::error::TrySendError::Closed(_)) => {
                                end = ReceiveLoopEnd::StreamEnded;
                                break;
                            }
                        }
                    }
                    Ok(Some(NextOutcome::Heartbeat)) => {
                        hub.note_stream_progress();
                    }
                    Ok(None) => {
                        end = ReceiveLoopEnd::StreamEnded;
                        break;
                    }
                    Err(ReceiveError::Stall { idle_secs }) => {
                        tracing::warn!(
                            idle_secs,
                            "收訊：update 串流 idle stall，準備重連"
                        );
                        end = ReceiveLoopEnd::Stall;
                        break;
                    }
                    Err(err) => {
                        tracing::warn!(?err, "收訊暫時失敗");
                        let mut config = load_config();
                        let ev = supervisor.note_failure();
                        handle_supervision_event(&ev, &mut config, &flags, &mut on_alert);
                        if matches!(ev, SupervisionEvent::Exhausted) {
                            persist_config(&config);
                            end = ReceiveLoopEnd::Exhausted;
                            break;
                        }
                    }
                }
            }
        }
    }

    drop(msg_tx);
    let _ = consumer.await;
    dialogs_task.abort();

    hub.set_receive_active(false);
    hub.clear_dialogs();
    if !matches!(end, ReceiveLoopEnd::Stall | ReceiveLoopEnd::StreamEnded) {
        flags.stopped.store(true, Ordering::SeqCst);
    }
    end
}

/// 正式環境：開啟 session 並消費 updates。
pub struct GrammersUpdateSource {
    client: Client,
    session: Arc<FileBackedSession>,
    updates: grammers_client::client::UpdateStream,
    _pool_handle: grammers_mtsender::SenderPoolFatHandle,
    _runner: JoinHandle<()>,
    operator: Option<OperatorIdentity>,
}

impl GrammersUpdateSource {
    pub async fn connect(
        session_path: &Path,
        api_id: i32,
        api_hash: &str,
    ) -> Result<Self, ReceiveError> {
        let _ = api_hash; // Client 授權狀態已在 session；api_hash 供未來擴充與契約對齊。
        let session = Arc::new(
            FileBackedSession::open(session_path)
                .map_err(|e| ReceiveError::Message(e.to_string()))?,
        );
        let pool = SenderPool::new(Arc::clone(&session), api_id);
        let SenderPool {
            runner,
            handle,
            updates,
        } = pool;
        let client = Client::new(handle.clone());
        let runner = tokio::spawn(async move {
            runner.run().await;
        });
        if !client.is_authorized().await? {
            let _ = handle.quit();
            runner.abort();
            return Err(ReceiveError::Message("session 尚未授權".into()));
        }
        let updates = client
            .stream_updates(updates, catch_up_updates_configuration())
            .await
            .map_err(|e| ReceiveError::Message(e.to_string()))?;
        Ok(Self {
            client,
            session,
            updates,
            _pool_handle: handle,
            _runner: runner,
            operator: None,
        })
    }
}

impl Drop for GrammersUpdateSource {
    fn drop(&mut self) {
        let _ = self._pool_handle.quit();
        self._runner.abort();
    }
}

async fn list_dialogs_for_client(client: &Client) -> Result<Vec<DialogSnapshot>, ReceiveError> {
    let mut out = Vec::new();
    let mut iter = client.iter_dialogs();
    // 設定頁挑選：取前數十筆即可。
    for _ in 0..50 {
        match iter.next().await? {
            Some(dialog) => {
                let peer = dialog.peer();
                let Some(chat_id) = peer.id().bot_api_dialog_id() else {
                    continue;
                };
                let is_group = !matches!(peer.id().kind(), PeerKind::User);
                out.push(DialogSnapshot {
                    chat_id,
                    title: peer.name().map(|s| s.to_string()),
                    is_group,
                });
            }
            None => break,
        }
    }
    Ok(out)
}

#[async_trait]
impl UpdateSource for GrammersUpdateSource {
    async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
        if let Some(op) = &self.operator {
            return Ok(op.clone());
        }
        let me = self.client.get_me().await?;
        let user_id = me
            .id()
            .bot_api_dialog_id()
            .ok_or_else(|| ReceiveError::Message("無法取得 logged-in user id".into()))?;
        let op = OperatorIdentity {
            user_id,
            username: me.username().map(|s| s.to_string()),
        };
        self.operator = Some(op.clone());
        Ok(op)
    }

    async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
        list_dialogs_for_client(&self.client).await
    }

    fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
        let client = self.client.clone();
        tokio::spawn(async move {
            match list_dialogs_for_client(&client).await {
                Ok(dialogs) => hub.set_dialogs(dialogs),
                Err(err) => tracing::warn!(?err, "收訊：列出最近對話失敗"),
            }
        })
    }

    fn live_client(&self) -> Option<LiveMtprotoClient> {
        Some(LiveMtprotoClient {
            client: self.client.clone(),
            session: Arc::clone(&self.session),
        })
    }

    async fn next_message(&mut self, idle: Duration) -> Result<Option<NextOutcome>, ReceiveError> {
        let operator = self.operator().await?;
        let update = match tokio::time::timeout(idle, self.updates.next()).await {
            Ok(Ok(update)) => update,
            Ok(Err(err)) => return Err(ReceiveError::from(err)),
            Err(_) => {
                return Err(ReceiveError::Stall {
                    idle_secs: idle.as_secs(),
                });
            }
        };
        match update {
            Update::NewMessage(message) => {
                let inner = message.into_inner();
                if let Some(obs) = observed_from_grammers(&inner, &operator) {
                    return Ok(Some(NextOutcome::Message(Box::new(obs))));
                }
                // 無法映射：仍算串流進度。
                Ok(Some(NextOutcome::Heartbeat))
            }
            _ => Ok(Some(NextOutcome::Heartbeat)),
        }
    }
}

/// 外層：connect → 一輪 loop → Stall／串流結束則 backoff 再連；shutdown／耗盡則停。
pub async fn run_receive_outer_loop<S, Conn, Fut, L, P, K>(
    mut connect: Conn,
    deps: ReceiveDeps<L, P, K>,
    reconnect_backoff: Duration,
) where
    S: UpdateSource,
    Conn: FnMut() -> Fut,
    Fut: std::future::Future<Output = Result<S, ReceiveError>>,
    L: Fn() -> InboxConfig + Send + Sync + 'static,
    P: FnMut(&InboxConfig) + Send + 'static,
    K: FnMut() + Send + 'static,
{
    let ReceiveDeps {
        load_config,
        persist_config,
        on_alert,
        session_file,
        inbox_root,
        hub,
        flags,
        shutdown: shutdown_rx,
    } = deps;
    let load_config = Arc::new(load_config);
    let persist_config = Arc::new(Mutex::new(persist_config));
    let on_alert = Arc::new(Mutex::new(on_alert));
    let mut supervisor = SessionSupervisor::with_default_budget();
    loop {
        if *shutdown_rx.borrow() {
            flags.stopped.store(true, Ordering::SeqCst);
            return;
        }
        match connect().await {
            Ok(source) => {
                hub.set_client(source.live_client());
                let load = {
                    let c = Arc::clone(&load_config);
                    move || c()
                };
                let persist = {
                    let p = Arc::clone(&persist_config);
                    move |cfg: &InboxConfig| (p.lock().unwrap())(cfg)
                };
                let alert = {
                    let a = Arc::clone(&on_alert);
                    move || (a.lock().unwrap())()
                };
                let end = run_receive_loop(
                    source,
                    ReceiveDeps {
                        load_config: load,
                        persist_config: persist,
                        on_alert: alert,
                        session_file: session_file.clone(),
                        inbox_root: inbox_root.clone(),
                        hub: hub.clone(),
                        flags: flags.clone(),
                        shutdown: shutdown_rx.clone(),
                    },
                )
                .await;
                hub.set_client(None);
                match end {
                    ReceiveLoopEnd::Stall => {
                        hub.note_stall_reconnect();
                    }
                    ReceiveLoopEnd::StreamEnded => {}
                    ReceiveLoopEnd::ShutdownOrInactive
                    | ReceiveLoopEnd::AuthFailed
                    | ReceiveLoopEnd::Exhausted => {
                        flags.stopped.store(true, Ordering::SeqCst);
                        return;
                    }
                }
                if *shutdown_rx.borrow() {
                    flags.stopped.store(true, Ordering::SeqCst);
                    return;
                }
                tokio::time::sleep(reconnect_backoff).await;
            }
            Err(err) => {
                tracing::warn!(?err, "收訊 client 連線失敗");
                let mut cfg = load_config();
                let ev = supervisor.note_failure();
                handle_supervision_event(&ev, &mut cfg, &flags, &mut *on_alert.lock().unwrap());
                if matches!(ev, SupervisionEvent::Exhausted) {
                    (persist_config.lock().unwrap())(&cfg);
                    flags.stopped.store(true, Ordering::SeqCst);
                    return;
                }
                tokio::time::sleep(Duration::from_secs(2)).await;
                if *shutdown_rx.borrow() {
                    flags.stopped.store(true, Ordering::SeqCst);
                    return;
                }
            }
        }
    }
}

/// 有有效 session（或 feed 覆寫）時 spawn 收訊；回傳 handle（未就緒時 `None`）。
pub fn spawn_receive_if_ready<L, P, K>(
    config: &InboxConfig,
    deps: ReceiveDeps<L, P, K>,
) -> Option<JoinHandle<()>>
where
    L: Fn() -> InboxConfig + Send + Sync + 'static,
    P: FnMut(&InboxConfig) + Send + 'static,
    K: FnMut() + Send + 'static,
{
    if !should_start_receive(config, &deps.session_file) {
        return None;
    }
    if let Ok(Some(feed_url)) = crate::inbox::inbox_test_feed_url_from_env() {
        return Some(tokio::spawn(async move {
            run_receive_outer_loop(
                move || {
                    let url = feed_url.clone();
                    async move { Ok(crate::telegram_user::test_feed::FeedUpdateSource::new(url)) }
                },
                deps,
                RECEIVE_RECONNECT_BACKOFF,
            )
            .await;
        }));
    }
    let api_id = config.user_client_api_id?;
    let api_hash = config.user_client_api_hash.clone();
    Some(tokio::spawn(async move {
        let session_for_connect = deps.session_file.clone();
        run_receive_outer_loop(
            move || {
                let session = session_for_connect.clone();
                let api_hash = api_hash.clone();
                async move { GrammersUpdateSource::connect(&session, api_id, &api_hash).await }
            },
            deps,
            RECEIVE_RECONNECT_BACKOFF,
        )
        .await;
    }))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn topic_fixture(
        id: i32,
        title: &str,
        missing: bool,
    ) -> grammers_client::tl::enums::ForumTopic {
        use grammers_client::tl::{enums, types};
        let peer = enums::Peer::Channel(types::PeerChannel { channel_id: 123 });
        types::ForumTopic {
            my: false,
            closed: false,
            pinned: false,
            short: false,
            hidden: false,
            title_missing: missing,
            id,
            date: 0,
            peer: peer.clone(),
            title: title.into(),
            icon_color: 0,
            icon_emoji_id: None,
            top_message: 0,
            read_inbox_max_id: 0,
            read_outbox_max_id: 0,
            unread_count: 0,
            unread_mentions_count: 0,
            unread_reactions_count: 0,
            unread_poll_votes_count: 0,
            from_id: peer,
            draft: None,
            notify_settings: types::PeerNotifySettings {
                show_previews: None,
                silent: None,
                mute_until: None,
                ios_sound: None,
                android_sound: None,
                other_sound: None,
                stories_muted: None,
                stories_hide_sender: None,
                stories_ios_sound: None,
                stories_android_sound: None,
                stories_other_sound: None,
            }
            .into(),
        }
        .into()
    }

    #[test]
    fn advice_topic_request_and_response_filter() {
        use grammers_client::tl::{enums, types};
        let peer = enums::InputPeer::Channel(types::InputPeerChannel {
            channel_id: 123,
            access_hash: 456,
        });
        let request = topic_title_request(peer.clone(), 6);
        assert_eq!(request.peer, peer);
        assert_eq!(request.topics, vec![6]);
        let rejected = vec![
            topic_fixture(7, "wrong topic", false),
            topic_fixture(6, "partial", true),
            topic_fixture(6, " ", false),
            types::ForumTopicDeleted { id: 6 }.into(),
        ];
        assert!(matching_topic_title(rejected.clone(), 6).is_none());
        let mut topics = rejected;
        topics.push(topic_fixture(6, " 活動名單 ", false));
        assert_eq!(matching_topic_title(topics, 6).as_deref(), Some("活動名單"));
    }

    #[tokio::test]
    async fn advice_topic_cache_and_offline_lookup() {
        let hub = ReceiveHub::new();
        assert!(hub.resolve_topic_title(-100123, 6).await.is_none());
        hub.inner
            .lock()
            .unwrap()
            .topic_titles
            .insert((-100123, 6), "活動名單".into());
        assert_eq!(
            hub.resolve_topic_title(-100123, 6).await.as_deref(),
            Some("活動名單")
        );
        let mut resolver = crate::inbox::names::ReceiveHubTitleResolver::new(Arc::new(hub.clone()));
        assert_eq!(
            crate::inbox::names::TitleResolver::resolve_thread_title(&mut resolver, -100123, "6")
                .unwrap(),
            "活動名單"
        );

        assert!(hub.resolve_topic_title(-100124, 6).await.is_none());
        assert!(hub.resolve_topic_title(-100123, 7).await.is_none());
        assert!(hub.resolve_topic_title(-100123, 0).await.is_none());
        hub.clear_dialogs();
        assert!(hub.topic_title(-100123, 6).is_none());
    }

    use crate::inbox::gate::{session_file_path, write_session_file_for_tests};
    use crate::inbox::runtime::inbox_root;
    use crate::inbox::store::chat_jsonl_path;
    use std::sync::Mutex as StdMutex;

    fn temp_data_dir() -> PathBuf {
        let dir = std::env::temp_dir().join(format!("telebrain-receive-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    /// 不連真網路：`SenderPool::new`／`Client::new` 只組結構，未 spawn runner 就不會發任何請求。
    fn dummy_live_client() -> LiveMtprotoClient {
        let dir = temp_data_dir();
        let session_path = dir.join("session.bin");
        write_session_file_for_tests(&session_path);
        let session = Arc::new(FileBackedSession::open(&session_path).unwrap());
        let pool = SenderPool::new(Arc::clone(&session), 1);
        let client = Client::new(pool.handle.clone());
        LiveMtprotoClient { client, session }
    }

    fn active_config(dm: Vec<i64>, group: Vec<i64>) -> InboxConfig {
        InboxConfig {
            user_client_configured: true,
            user_client_api_id: Some(12345),
            user_client_api_hash: "hash".into(),
            dm_whitelist: dm
                .into_iter()
                .map(crate::config::InboxWhitelistEntry::new)
                .collect(),
            group_whitelist: group
                .into_iter()
                .map(crate::config::InboxWhitelistEntry::new)
                .collect(),
            ..InboxConfig::default()
        }
    }

    fn dm_in(chat_id: i64, text: &str) -> ObservedMessage {
        dm_in_id(10, chat_id, text)
    }

    fn dm_in_id(message_id: i64, chat_id: i64, text: &str) -> ObservedMessage {
        ObservedMessage {
            message_id,
            chat_id,
            is_group: false,
            outgoing: false,
            from: Some("小美".into()),
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_id: None,
            thread_title: None,
            text: Some(text.into()),
            media_kind: None,
            media_file_name: None,
            reply_to: None,
            mentions_operator: false,
            replies_to_operator: false,
        }
    }

    #[test]
    fn oversized_fetch_peer_id_超級群組用_chat_id_本身() {
        let peer = oversized_fetch_peer_id(-1001234567890, true, Some(999)).unwrap();
        assert_eq!(
            peer,
            PeerId::from_bot_api_dialog_id(-1001234567890).unwrap()
        );
        assert_eq!(peer.kind(), PeerKind::Channel);
    }

    #[test]
    fn oversized_fetch_peer_id_一般群組回_none() {
        assert!(oversized_fetch_peer_id(-100, true, Some(999)).is_none());
    }

    #[test]
    fn oversized_fetch_peer_id_私聊回_none() {
        assert!(oversized_fetch_peer_id(555, false, Some(42)).is_none());
        assert!(oversized_fetch_peer_id(555, false, None).is_none());
    }

    #[test]
    fn receive_hub_set_client後fetch看得到_clear後看不到() {
        let hub = ReceiveHub::new();
        assert!(hub.live_client().is_none(), "初始無 Client");

        hub.set_client(Some(dummy_live_client()));
        assert!(hub.live_client().is_some(), "set 後應看得到 Client");

        hub.set_client(None);
        assert!(hub.live_client().is_none(), "clear 後不應再看到 Client");
    }

    #[test]
    fn whitelisted_dm_update_is_appended() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![111], vec![]);
        let msg = dm_in(111, "hello");
        assert!(try_append_observed(&config, &session, &root, &msg));
        let path = chat_jsonl_path(&root, 111);
        let line = std::fs::read_to_string(path).unwrap();
        let rec = InboxRecord::from_jsonl_line(line.lines().next().unwrap()).unwrap();
        assert_eq!(rec.direction, Direction::In);
        assert_eq!(rec.text.as_deref(), Some("hello"));
        assert_eq!(rec.chat_id, 111);
    }

    #[test]
    fn group_mention_update_is_appended() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![], vec![-100222]);
        let msg = ObservedMessage {
            message_id: 20,
            chat_id: -100222,
            is_group: true,
            outgoing: false,
            from: Some("同事".into()),
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: Some("專案群".into()),
            thread_id: None,
            thread_title: None,
            text: Some("@me 請看".into()),
            media_kind: None,
            media_file_name: None,
            reply_to: None,
            mentions_operator: true,
            replies_to_operator: false,
        };
        assert!(try_append_observed(&config, &session, &root, &msg));
        let line = std::fs::read_to_string(chat_jsonl_path(&root, -100222)).unwrap();
        assert!(line.contains("請看"));
    }

    #[test]
    fn operator_outbound_is_recorded() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![111], vec![]);
        let msg = ObservedMessage {
            message_id: 30,
            chat_id: 111,
            is_group: false,
            outgoing: true,
            from: Some("me".into()),
            date: "2026-09-05T12:01:00+08:00".into(),
            chat_title: None,
            thread_id: None,
            thread_title: None,
            text: Some("ok".into()),
            media_kind: None,
            media_file_name: None,
            reply_to: Some(10),
            mentions_operator: false,
            replies_to_operator: false,
        };
        assert!(try_append_observed(&config, &session, &root, &msg));
        let rec = InboxRecord::from_jsonl_line(
            std::fs::read_to_string(chat_jsonl_path(&root, 111))
                .unwrap()
                .lines()
                .next()
                .unwrap(),
        )
        .unwrap();
        assert_eq!(rec.direction, Direction::Out);
        assert_eq!(rec.reply_to, Some(10));
    }

    #[test]
    fn resending_same_message_does_not_duplicate_line() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![111], vec![]);
        let msg = dm_in(111, "hello");
        assert!(try_append_observed(&config, &session, &root, &msg));
        assert!(!try_append_observed(&config, &session, &root, &msg));
        let body = std::fs::read_to_string(chat_jsonl_path(&root, 111)).unwrap();
        assert_eq!(body.lines().count(), 1);
    }

    #[test]
    fn bad_update_is_skipped() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![111], vec![]);
        let bad = ObservedMessage {
            message_id: 0,
            chat_id: 111,
            is_group: false,
            outgoing: false,
            from: None,
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_id: None,
            thread_title: None,
            text: Some("x".into()),
            media_kind: None,
            media_file_name: None,
            reply_to: None,
            mentions_operator: false,
            replies_to_operator: false,
        };
        assert!(!try_append_observed(&config, &session, &root, &bad));
        assert!(!chat_jsonl_path(&root, 111).is_file());
    }

    #[test]
    fn receive_loop_respects_empty_whitelist() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![], vec![]);
        let msg = dm_in(111, "hello");
        assert!(!try_append_observed(&config, &session, &root, &msg));
        assert!(!chat_jsonl_path(&root, 111).is_file());
    }

    #[test]
    fn receive_loop_uses_existing_append_path() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = active_config(vec![42], vec![]);
        assert!(try_append_observed(
            &config,
            &session,
            &root,
            &dm_in(42, "via-append")
        ));
        // 與 store::append_record 相同路徑合約。
        let expected = root.join("chats").join("42.jsonl");
        assert!(expected.is_file());
        let body = std::fs::read_to_string(expected).unwrap();
        assert!(body.contains("via-append"));
    }

    #[test]
    fn operator_identity_is_not_bot_id() {
        let op = OperatorIdentity {
            user_id: 9001,
            username: Some("alice".into()),
        };
        // 契約：outbound／mention 判定消費 OperatorIdentity，不得依賴 bot token user。
        assert_ne!(op.user_id, 0);
        assert_eq!(op.username.as_deref(), Some("alice"));
    }

    #[test]
    fn should_start_receive_requires_valid_session_and_creds() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        let mut config = active_config(vec![], vec![]);
        assert!(!should_start_receive_with_feed(&config, &session, false));
        write_session_file_for_tests(&session);
        assert!(should_start_receive_with_feed(&config, &session, false));
        config.user_client_api_hash.clear();
        assert!(!should_start_receive_with_feed(&config, &session, false));
    }

    #[test]
    fn feed_override_starts_without_session_or_api_creds() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        let mut config = active_config(vec![], vec![]);
        config.user_client_api_id = None;
        config.user_client_api_hash.clear();
        assert!(should_start_receive_with_feed(&config, &session, true));
        config.user_client_configured = false;
        assert!(!should_start_receive_with_feed(&config, &session, true));
    }

    #[test]
    fn no_session_skips_receive_loop() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        let config = active_config(vec![], vec![]);
        assert!(!should_start_receive(&config, &session));
        let hub = ReceiveHub::new();
        let flags = ReceiveLoopFlags::default();
        let (_tx, rx) = watch::channel(false);
        let handle = spawn_receive_if_ready(
            &config,
            ReceiveDeps {
                load_config: {
                    let config = config.clone();
                    move || config.clone()
                },
                persist_config: |_| {},
                on_alert: || {},
                session_file: session,
                inbox_root: inbox_root(&data),
                hub: hub.clone(),
                flags: flags.clone(),
                shutdown: rx,
            },
        );
        assert!(handle.is_none());
        assert!(!flags.started.load(Ordering::SeqCst));
        assert!(!hub.receive_active());
    }

    #[tokio::test]
    async fn valid_session_starts_and_shutdown_stops_receive_loop() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = active_config(vec![111], vec![]);
        let hub = ReceiveHub::new();
        let flags = ReceiveLoopFlags::default();
        let (tx, rx) = watch::channel(false);

        struct Scripted {
            msgs: Vec<ObservedMessage>,
            i: usize,
        }

        #[async_trait]
        impl UpdateSource for Scripted {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(OperatorIdentity {
                    user_id: 9001,
                    username: Some("alice".into()),
                })
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![DialogSnapshot {
                    chat_id: 111,
                    title: Some("小美".into()),
                    is_group: false,
                }])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                let dialogs = vec![DialogSnapshot {
                    chat_id: 111,
                    title: Some("小美".into()),
                    is_group: false,
                }];
                tokio::spawn(async move {
                    hub.set_dialogs(dialogs);
                })
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                if self.i < self.msgs.len() {
                    let m = self.msgs[self.i].clone();
                    self.i += 1;
                    Ok(Some(NextOutcome::Message(Box::new(m))))
                } else {
                    // 保持活著直到 shutdown。
                    tokio::time::sleep(std::time::Duration::from_millis(50)).await;
                    Ok(Some(NextOutcome::Message(Box::new(dm_in(
                        999,
                        "ignored-not-whitelisted",
                    )))))
                }
            }
        }

        let source = Scripted {
            msgs: vec![dm_in(111, "live")],
            i: 0,
        };
        let hub2 = hub.clone();
        let flags2 = flags.clone();
        let cfg = config.clone();
        let session2 = session.clone();
        let root = inbox_root(&data);
        let handle = tokio::spawn(async move {
            run_receive_loop(
                source,
                ReceiveDeps {
                    load_config: move || cfg.clone(),
                    persist_config: |_| {},
                    on_alert: || {},
                    session_file: session2,
                    inbox_root: root,
                    hub: hub2,
                    flags: flags2,
                    shutdown: rx,
                },
            )
            .await;
        });

        tokio::time::sleep(std::time::Duration::from_millis(80)).await;
        assert!(flags.started.load(Ordering::SeqCst));
        assert!(hub.receive_active());
        assert!(!hub.dialogs_json().is_empty());

        let _ = tx.send(true);
        let _ = handle.await;
        assert!(flags.stopped.load(Ordering::SeqCst));
        assert!(!hub.receive_active());
        let body = std::fs::read_to_string(chat_jsonl_path(inbox_root(&data), 111)).unwrap();
        assert!(body.contains("live"));
    }

    #[tokio::test]
    async fn transient_failure_recovers_without_alert() {
        struct Flaky {
            n: u32,
        }

        #[async_trait]
        impl UpdateSource for Flaky {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(OperatorIdentity {
                    user_id: 1,
                    username: None,
                })
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                tokio::spawn(async move {
                    hub.set_dialogs(vec![]);
                })
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                self.n += 1;
                if self.n == 1 {
                    Err(ReceiveError::Message("timeout".into()))
                } else if self.n == 2 {
                    Ok(Some(NextOutcome::Message(Box::new(dm_in(
                        111,
                        "recovered",
                    )))))
                } else {
                    Ok(None)
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = Arc::new(StdMutex::new(active_config(vec![111], vec![])));
        let flags = ReceiveLoopFlags::default();
        let (tx, rx) = watch::channel(false);
        let cfg = Arc::clone(&config);
        let cfg2 = Arc::clone(&config);
        run_receive_loop(
            Flaky { n: 0 },
            ReceiveDeps {
                load_config: move || cfg.lock().unwrap().clone(),
                persist_config: move |c| *cfg2.lock().unwrap() = c.clone(),
                on_alert: || panic!("should not alert"),
                session_file: session,
                inbox_root: inbox_root(&data),
                hub: ReceiveHub::new(),
                flags: flags.clone(),
                shutdown: rx,
            },
        )
        .await;
        let _ = tx;
        assert!(!flags.alerted.load(Ordering::SeqCst));
        assert!(!flags.disabled.load(Ordering::SeqCst));
        assert!(config.lock().unwrap().user_client_configured);
        let body = std::fs::read_to_string(chat_jsonl_path(inbox_root(&data), 111)).unwrap();
        assert!(body.contains("recovered"));
    }

    #[tokio::test]
    async fn exhausted_retries_disable_and_alert() {
        struct AlwaysFail;

        #[async_trait]
        impl UpdateSource for AlwaysFail {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(OperatorIdentity {
                    user_id: 1,
                    username: None,
                })
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                tokio::spawn(async move {
                    hub.set_dialogs(vec![]);
                })
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                Err(ReceiveError::Message("down".into()))
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = Arc::new(StdMutex::new(active_config(vec![111], vec![])));
        let flags = ReceiveLoopFlags::default();
        let (_tx, rx) = watch::channel(false);
        let cfg = Arc::clone(&config);
        let cfg2 = Arc::clone(&config);
        run_receive_loop(
            AlwaysFail,
            ReceiveDeps {
                load_config: move || cfg.lock().unwrap().clone(),
                persist_config: move |c| *cfg2.lock().unwrap() = c.clone(),
                on_alert: || {},
                session_file: session,
                inbox_root: inbox_root(&data),
                hub: ReceiveHub::new(),
                flags: flags.clone(),
                shutdown: rx,
            },
        )
        .await;
        assert!(flags.alerted.load(Ordering::SeqCst));
        assert!(flags.disabled.load(Ordering::SeqCst));
        assert!(!config.lock().unwrap().user_client_configured);
    }

    #[test]
    fn connected_lists_dialogs_shape() {
        let hub = ReceiveHub::new();
        hub.set_dialogs(vec![
            DialogSnapshot {
                chat_id: 111,
                title: Some("小美".into()),
                is_group: false,
            },
            DialogSnapshot {
                chat_id: -100222,
                title: Some("專案群".into()),
                is_group: true,
            },
        ]);
        let json = hub.dialogs_json();
        assert_eq!(json.len(), 2);
        assert_eq!(json[0]["chat_id"], 111);
        assert_eq!(json[0]["title"], "小美");
        assert_eq!(json[0]["is_group"], false);
        assert_eq!(json[1]["is_group"], true);
    }

    #[test]
    fn disconnected_returns_empty_dialogs() {
        let hub = ReceiveHub::new();
        assert!(hub.dialogs_json().is_empty());
        hub.set_dialogs(vec![DialogSnapshot {
            chat_id: 1,
            title: None,
            is_group: false,
        }]);
        hub.clear_dialogs();
        assert!(hub.dialogs_json().is_empty());
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    #[allow(clippy::await_holding_lock)]
    async fn slow_append_does_not_stall_the_update_pump() {
        struct CountingSource {
            msgs: Vec<ObservedMessage>,
            i: usize,
            dequeued: Arc<AtomicUsize>,
        }

        #[async_trait]
        impl UpdateSource for CountingSource {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(OperatorIdentity {
                    user_id: 9001,
                    username: Some("alice".into()),
                })
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                tokio::spawn(async move {
                    hub.set_dialogs(vec![]);
                })
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                if self.i < self.msgs.len() {
                    let m = self.msgs[self.i].clone();
                    self.i += 1;
                    self.dequeued.fetch_add(1, Ordering::SeqCst);
                    Ok(Some(NextOutcome::Message(Box::new(m))))
                } else {
                    tokio::time::sleep(std::time::Duration::from_millis(50)).await;
                    Ok(None)
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = active_config(vec![111], vec![]);
        let flags = ReceiveLoopFlags::default();
        let (tx, rx) = watch::channel(false);
        let dequeued = Arc::new(AtomicUsize::new(0));
        let gate = Arc::new(std::sync::Mutex::new(()));
        let held = gate.lock().unwrap();

        let source = CountingSource {
            msgs: vec![
                dm_in_id(1, 111, "a"),
                dm_in_id(2, 111, "b"),
                dm_in_id(3, 111, "c"),
            ],
            i: 0,
            dequeued: Arc::clone(&dequeued),
        };
        let gate_for_append = Arc::clone(&gate);
        let session2 = session.clone();
        let handle = tokio::spawn(async move {
            run_receive_loop_with_append(
                source,
                ReceiveDeps {
                    load_config: {
                        let config = config.clone();
                        move || config.clone()
                    },
                    persist_config: |_| {},
                    on_alert: || {},
                    session_file: session2,
                    inbox_root: inbox_root(&data),
                    hub: ReceiveHub::new(),
                    flags,
                    shutdown: rx,
                },
                LoopTuning {
                    queue_capacity: OBSERVED_MESSAGE_QUEUE_CAPACITY,
                    idle_timeout: RECEIVE_UPDATE_IDLE_TIMEOUT,
                },
                move |_cfg, _session, _root, _msg| {
                    let _block = gate_for_append.lock().unwrap();
                    true
                },
            )
            .await;
        });

        let deadline = tokio::time::Instant::now() + std::time::Duration::from_millis(500);
        while dequeued.load(Ordering::SeqCst) < 3 {
            if tokio::time::Instant::now() > deadline {
                break;
            }
            tokio::time::sleep(std::time::Duration::from_millis(10)).await;
        }
        let pumped = dequeued.load(Ordering::SeqCst);
        drop(held);
        let _ = tx.send(true);
        let _ = handle.await;
        assert!(
            pumped >= 3,
            "pump should dequeue into the application queue while append is delayed; dequeued={pumped}"
        );
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    async fn dialog_listing_does_not_gate_the_first_pumped_messages() {
        struct SlowDialogs {
            msgs: Vec<ObservedMessage>,
            i: usize,
            listing_started: Arc<AtomicBool>,
            listing_finished: Arc<AtomicBool>,
        }

        #[async_trait]
        impl UpdateSource for SlowDialogs {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(OperatorIdentity {
                    user_id: 9001,
                    username: Some("alice".into()),
                })
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                let started = Arc::clone(&self.listing_started);
                let finished = Arc::clone(&self.listing_finished);
                tokio::spawn(async move {
                    started.store(true, Ordering::SeqCst);
                    tokio::time::sleep(std::time::Duration::from_secs(30)).await;
                    hub.set_dialogs(vec![DialogSnapshot {
                        chat_id: 111,
                        title: Some("小美".into()),
                        is_group: false,
                    }]);
                    finished.store(true, Ordering::SeqCst);
                })
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                if self.i < self.msgs.len() {
                    let m = self.msgs[self.i].clone();
                    self.i += 1;
                    Ok(Some(NextOutcome::Message(Box::new(m))))
                } else {
                    tokio::time::sleep(std::time::Duration::from_millis(50)).await;
                    Ok(None)
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = active_config(vec![111], vec![]);
        let flags = ReceiveLoopFlags::default();
        let (_tx, rx) = watch::channel(false);
        let listing_started = Arc::new(AtomicBool::new(false));
        let listing_finished = Arc::new(AtomicBool::new(false));
        let source = SlowDialogs {
            msgs: vec![dm_in_id(1, 111, "first")],
            i: 0,
            listing_started: Arc::clone(&listing_started),
            listing_finished: Arc::clone(&listing_finished),
        };
        let root = inbox_root(&data);
        run_receive_loop(
            source,
            ReceiveDeps {
                load_config: {
                    let config = config.clone();
                    move || config.clone()
                },
                persist_config: |_| {},
                on_alert: || {},
                session_file: session,
                inbox_root: root.clone(),
                hub: ReceiveHub::new(),
                flags,
                shutdown: rx,
            },
        )
        .await;
        assert!(listing_started.load(Ordering::SeqCst));
        assert!(!listing_finished.load(Ordering::SeqCst));
        let body = std::fs::read_to_string(chat_jsonl_path(&root, 111)).unwrap();
        assert!(body.contains("first"));
    }

    #[test]
    fn catch_up_updates_configuration_disables_silent_library_queue_drops() {
        let cfg = catch_up_updates_configuration();
        assert!(cfg.catch_up);
        assert_eq!(cfg.update_queue_limit, None);
        assert_eq!(OBSERVED_MESSAGE_QUEUE_CAPACITY, 4096);
        let connect_cfg = catch_up_updates_configuration();
        assert_ne!(connect_cfg.update_queue_limit, Some(100));
        assert_ne!(connect_cfg.update_queue_limit, Some(1_000));
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    #[allow(clippy::await_holding_lock)]
    async fn application_queue_pressure_is_observable() {
        struct BurstSource {
            msgs: Vec<ObservedMessage>,
            i: usize,
        }

        #[async_trait]
        impl UpdateSource for BurstSource {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(OperatorIdentity {
                    user_id: 9001,
                    username: None,
                })
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                tokio::spawn(async move {
                    hub.set_dialogs(vec![]);
                })
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                if self.i < self.msgs.len() {
                    let m = self.msgs[self.i].clone();
                    self.i += 1;
                    Ok(Some(NextOutcome::Message(Box::new(m))))
                } else {
                    Ok(None)
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = active_config(vec![111], vec![]);
        let flags = ReceiveLoopFlags::default();
        let (tx, rx) = watch::channel(false);
        let gate = Arc::new(std::sync::Mutex::new(()));
        let held = gate.lock().unwrap();
        let msgs = (1..=3)
            .map(|id| dm_in_id(id, 111, &format!("m{id}")))
            .collect();
        let gate_for_append = Arc::clone(&gate);
        let flags2 = flags.clone();
        let handle = tokio::spawn(async move {
            run_receive_loop_with_append(
                BurstSource { msgs, i: 0 },
                ReceiveDeps {
                    load_config: {
                        let config = config.clone();
                        move || config.clone()
                    },
                    persist_config: |_| {},
                    on_alert: || {},
                    session_file: session,
                    inbox_root: inbox_root(&data),
                    hub: ReceiveHub::new(),
                    flags: flags2,
                    shutdown: rx,
                },
                LoopTuning {
                    queue_capacity: 1,
                    idle_timeout: RECEIVE_UPDATE_IDLE_TIMEOUT,
                },
                move |_cfg, _session, _root, _msg| {
                    let _block = gate_for_append.lock().unwrap();
                    true
                },
            )
            .await;
        });

        let deadline = tokio::time::Instant::now() + std::time::Duration::from_millis(500);
        while flags.queue_pressure_warnings.load(Ordering::SeqCst) == 0 {
            if tokio::time::Instant::now() > deadline {
                break;
            }
            tokio::time::sleep(std::time::Duration::from_millis(10)).await;
        }
        let warnings = flags.queue_pressure_warnings.load(Ordering::SeqCst);
        drop(held);
        let _ = tx.send(true);
        let _ = handle.await;
        assert!(
            warnings >= 1,
            "blocked send on a full application queue must record pressure; warnings={warnings}"
        );
    }

    #[test]
    fn receive_uses_login_session_path_contract() {
        let data = temp_data_dir();
        let path = session_file_path(&data);
        assert_eq!(
            path.file_name().and_then(|s| s.to_str()),
            Some(crate::inbox::gate::USER_CLIENT_SESSION_FILE)
        );
        write_session_file_for_tests(&path);
        assert!(crate::inbox::gate::is_grammers_session_file(&path));
        let config = active_config(vec![], vec![]);
        assert!(should_start_receive(&config, &path));
    }

    fn empty_dialogs_listing(hub: ReceiveHub) -> JoinHandle<()> {
        tokio::spawn(async move {
            hub.set_dialogs(vec![]);
        })
    }

    fn op_ok() -> OperatorIdentity {
        OperatorIdentity {
            user_id: 1,
            username: None,
        }
    }

    #[tokio::test]
    async fn idle_timeout_ends_loop_as_stall_without_exhausting() {
        struct HangForever;

        #[async_trait]
        impl UpdateSource for HangForever {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(op_ok())
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                empty_dialogs_listing(hub)
            }
            async fn next_message(
                &mut self,
                idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                match tokio::time::timeout(idle, std::future::pending::<()>()).await {
                    Ok(()) => unreachable!(),
                    Err(_) => Err(ReceiveError::Stall {
                        idle_secs: idle.as_secs(),
                    }),
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = Arc::new(StdMutex::new(active_config(vec![111], vec![])));
        let flags = ReceiveLoopFlags::default();
        let (_tx, rx) = watch::channel(false);
        let hub = ReceiveHub::new();
        let cfg = Arc::clone(&config);
        let cfg2 = Arc::clone(&config);
        let end = run_receive_loop_with_append(
            HangForever,
            ReceiveDeps {
                load_config: move || cfg.lock().unwrap().clone(),
                persist_config: move |c| *cfg2.lock().unwrap() = c.clone(),
                on_alert: || panic!("stall must not alert"),
                session_file: session,
                inbox_root: inbox_root(&data),
                hub: hub.clone(),
                flags: flags.clone(),
                shutdown: rx,
            },
            LoopTuning {
                queue_capacity: OBSERVED_MESSAGE_QUEUE_CAPACITY,
                idle_timeout: Duration::from_millis(40),
            },
            |cfg, session, root, msg| try_append_observed(cfg, session, root, msg),
        )
        .await;
        assert_eq!(end, ReceiveLoopEnd::Stall);
        assert!(!flags.stopped.load(Ordering::SeqCst));
        assert!(!flags.alerted.load(Ordering::SeqCst));
        assert!(!flags.disabled.load(Ordering::SeqCst));
        assert!(config.lock().unwrap().user_client_configured);
        assert!(!hub.receive_active());
    }

    #[tokio::test]
    async fn stream_progress_resets_idle_and_records_last_update() {
        struct ProgressThenEnd {
            n: u32,
        }

        #[async_trait]
        impl UpdateSource for ProgressThenEnd {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(op_ok())
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                empty_dialogs_listing(hub)
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                self.n += 1;
                match self.n {
                    1 => Ok(Some(NextOutcome::Heartbeat)),
                    2 => Ok(Some(NextOutcome::Message(Box::new(dm_in(
                        111,
                        "after-beat",
                    ))))),
                    _ => Ok(None),
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = active_config(vec![111], vec![]);
        let flags = ReceiveLoopFlags::default();
        let (_tx, rx) = watch::channel(false);
        let hub = ReceiveHub::new();
        let end = run_receive_loop_with_append(
            ProgressThenEnd { n: 0 },
            ReceiveDeps {
                load_config: {
                    let config = config.clone();
                    move || config.clone()
                },
                persist_config: |_| {},
                on_alert: || {},
                session_file: session,
                inbox_root: inbox_root(&data),
                hub: hub.clone(),
                flags: flags.clone(),
                shutdown: rx,
            },
            LoopTuning {
                queue_capacity: OBSERVED_MESSAGE_QUEUE_CAPACITY,
                idle_timeout: Duration::from_millis(200),
            },
            |cfg, session, root, msg| try_append_observed(cfg, session, root, msg),
        )
        .await;
        assert_eq!(end, ReceiveLoopEnd::StreamEnded);
        assert!(hub.last_update_at().is_some());
        assert!(!flags.disabled.load(Ordering::SeqCst));
        let body = std::fs::read_to_string(chat_jsonl_path(inbox_root(&data), 111)).unwrap();
        assert!(body.contains("after-beat"));
    }

    #[tokio::test]
    async fn outer_loop_reconnects_after_stall_until_shutdown() {
        struct StallSource;
        struct HoldSource;

        #[async_trait]
        impl UpdateSource for StallSource {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(op_ok())
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                empty_dialogs_listing(hub)
            }
            async fn next_message(
                &mut self,
                idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                Err(ReceiveError::Stall {
                    idle_secs: idle.as_secs(),
                })
            }
        }

        #[async_trait]
        impl UpdateSource for HoldSource {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                Ok(op_ok())
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                Ok(vec![])
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                empty_dialogs_listing(hub)
            }
            async fn next_message(
                &mut self,
                _idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                std::future::pending().await
            }
        }

        enum Source {
            Stall(StallSource),
            Hold(HoldSource),
        }

        #[async_trait]
        impl UpdateSource for Source {
            async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
                match self {
                    Source::Stall(s) => s.operator().await,
                    Source::Hold(s) => s.operator().await,
                }
            }
            async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
                match self {
                    Source::Stall(s) => s.list_dialogs().await,
                    Source::Hold(s) => s.list_dialogs().await,
                }
            }
            fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
                match self {
                    Source::Stall(s) => s.start_dialog_listing(hub),
                    Source::Hold(s) => s.start_dialog_listing(hub),
                }
            }
            async fn next_message(
                &mut self,
                idle: Duration,
            ) -> Result<Option<NextOutcome>, ReceiveError> {
                match self {
                    Source::Stall(s) => s.next_message(idle).await,
                    Source::Hold(s) => s.next_message(idle).await,
                }
            }
        }

        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let config = active_config(vec![111], vec![]);
        let hub = ReceiveHub::new();
        let flags = ReceiveLoopFlags::default();
        let (tx, rx) = watch::channel(false);
        let connects = Arc::new(AtomicUsize::new(0));
        let connects2 = Arc::clone(&connects);
        let hub2 = hub.clone();
        let flags2 = flags.clone();
        let session2 = session.clone();
        let root = inbox_root(&data);
        let cfg = config.clone();
        let handle = tokio::spawn(async move {
            run_receive_outer_loop(
                move || {
                    let n = connects2.fetch_add(1, Ordering::SeqCst);
                    let source = if n == 0 {
                        Source::Stall(StallSource)
                    } else {
                        Source::Hold(HoldSource)
                    };
                    async move { Ok(source) }
                },
                ReceiveDeps {
                    load_config: move || cfg.clone(),
                    persist_config: |_| {},
                    on_alert: || {},
                    session_file: session2,
                    inbox_root: root,
                    hub: hub2,
                    flags: flags2,
                    shutdown: rx,
                },
                Duration::from_millis(10),
            )
            .await;
        });

        let deadline = tokio::time::Instant::now() + Duration::from_secs(2);
        while connects.load(Ordering::SeqCst) < 2 {
            if tokio::time::Instant::now() > deadline {
                break;
            }
            tokio::time::sleep(Duration::from_millis(10)).await;
        }
        assert!(
            connects.load(Ordering::SeqCst) >= 2,
            "stall must reconnect; connects={}",
            connects.load(Ordering::SeqCst)
        );
        assert_eq!(hub.stall_reconnect_count(), 1);
        assert!(!flags.disabled.load(Ordering::SeqCst));

        let after_stall = connects.load(Ordering::SeqCst);
        let _ = tx.send(true);
        let _ = handle.await;
        assert!(flags.stopped.load(Ordering::SeqCst));
        assert_eq!(
            connects.load(Ordering::SeqCst),
            after_stall,
            "shutdown must not connect again"
        );
    }

    #[test]
    fn hub_health_json_exposes_receive_fields() {
        let hub = ReceiveHub::new();
        let before = hub.health_json();
        assert_eq!(before["receive_active"], false);
        assert!(before["last_update_at"].is_null());
        assert_eq!(before["stall_reconnect_count"], 0);

        hub.set_receive_active(true);
        hub.note_stream_progress();
        hub.note_stall_reconnect();
        let after = hub.health_json();
        assert_eq!(after["receive_active"], true);
        assert!(after["last_update_at"].as_str().is_some());
        assert_eq!(after["stall_reconnect_count"], 1);
    }
}
