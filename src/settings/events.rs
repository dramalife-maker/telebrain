//! 控制台即時事件中心：資料表變更與非 DB 狀態主題的合併廣播。

use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use tokio::sync::{Notify, broadcast, watch};
use tokio::task::JoinHandle;

/// 全部主題（含非資料庫）。
pub const ALL_TOPICS: &[&str] = &[
    "todos",
    "todo-sync",
    "schedules",
    "inbox",
    "advice-thread",
    "memory",
    "projects",
    "sessions",
    "settings",
    "status",
    "brain",
    "logs",
];

/// 資料表名稱對應的事件主題；未列出的表不產生事件。
/// `inbox_advice_batches` 同時對應 `inbox` 與 `advice-thread`。
pub fn table_topics(table: &str) -> &'static [&'static str] {
    match table {
        "todos" | "todo_types" => &["todos"],
        "todo_connectors" | "todo_sync_settings" | "todo_sync_links" | "todo_sync_runs" => {
            &["todo-sync"]
        }
        "schedules" | "followups" => &["schedules"],
        "inbox_candidates" | "inbox_advice_inputs" => &["inbox"],
        "inbox_advice_messages" => &["advice-thread"],
        "inbox_advice_batches" => &["inbox", "advice-thread"],
        "memories" => &["memory"],
        "projects" | "project_proposals" => &["projects"],
        "sessions" => &["sessions"],
        "app_settings" | "agents" | "agent_models" | "chat_allowed" | "inbox_whitelist" => {
            &["settings"]
        }
        _ => &[],
    }
}

const TOPIC_COUNT: usize = 12;

fn topic_index(topic: &str) -> Option<usize> {
    ALL_TOPICS.iter().position(|t| *t == topic)
}

/// 合併視窗：同一主題在此期間多次標記只送出一次。
pub const COALESCE_MS: u64 = 200;

/// broadcast 容量；訂閱者落後超過此量會收到 lagged。
pub const BROADCAST_CAPACITY: usize = 64;

/// 同時開啟的 SSE 連線上限。
pub const MAX_SSE_CONNECTIONS: usize = 16;

/// 非資料庫狀態比對間隔。
pub const NON_DB_POLL_INTERVAL: Duration = Duration::from_secs(1);

/// 非資料庫指紋來源（測試可替換）。
#[async_trait::async_trait]
pub trait NonDbSources: Send + Sync {
    async fn status_fp(&self) -> u64;
    async fn brain_fp(&self) -> u64;
    async fn logs_fp(&self) -> u64;
}

/// 控制台即時事件中心。
pub struct EventHub {
    tx: broadcast::Sender<String>,
    pending: [AtomicBool; TOPIC_COUNT],
    notify: Notify,
    /// 目前開啟的 SSE 訂閱數（供非 DB 偵測略過用）。
    subscribers: AtomicUsize,
    /// `true` 時背景任務必須結束。
    shutdown_tx: watch::Sender<bool>,
    coalesce_handle: Mutex<Option<JoinHandle<()>>>,
    non_db_handle: Mutex<Option<JoinHandle<()>>>,
}

impl EventHub {
    /// 建立事件中心並啟動 200ms 合併背景任務。
    pub fn new() -> Arc<Self> {
        let (tx, _) = broadcast::channel(BROADCAST_CAPACITY);
        let (shutdown_tx, shutdown_rx) = watch::channel(false);
        let hub = Arc::new(Self {
            tx,
            pending: std::array::from_fn(|_| AtomicBool::new(false)),
            notify: Notify::new(),
            subscribers: AtomicUsize::new(0),
            shutdown_tx,
            coalesce_handle: Mutex::new(None),
            non_db_handle: Mutex::new(None),
        });
        let worker = Arc::clone(&hub);
        let handle = tokio::spawn(async move {
            worker.coalesce_loop(shutdown_rx).await;
        });
        *hub.coalesce_handle.lock().unwrap() = Some(handle);
        hub
    }

    /// 通知背景任務結束並等待它們退出（不再持有本 hub／來源的 Arc）。
    pub async fn shutdown_and_join(&self) {
        let _ = self.shutdown_tx.send(true);
        self.notify.notify_waiters();
        let coalesce = self.coalesce_handle.lock().unwrap().take();
        let non_db = self.non_db_handle.lock().unwrap().take();
        if let Some(handle) = coalesce {
            let _ = handle.await;
        }
        if let Some(handle) = non_db {
            let _ = handle.await;
        }
    }

    /// 訂閱主題名稱廣播。
    pub fn subscribe(&self) -> broadcast::Receiver<String> {
        self.tx.subscribe()
    }

    /// 目前訂閱者數。
    pub fn subscriber_count(&self) -> usize {
        self.subscribers.load(Ordering::SeqCst)
    }

    /// 嘗試登記一條 SSE 連線；已達上限時回傳 false。
    pub fn try_add_subscriber(&self) -> bool {
        let mut cur = self.subscribers.load(Ordering::SeqCst);
        loop {
            if cur >= MAX_SSE_CONNECTIONS {
                return false;
            }
            match self.subscribers.compare_exchange(
                cur,
                cur + 1,
                Ordering::SeqCst,
                Ordering::SeqCst,
            ) {
                Ok(_) => return true,
                Err(actual) => cur = actual,
            }
        }
    }

    /// SSE 連線結束時呼叫。
    pub fn remove_subscriber(&self) {
        self.subscribers.fetch_sub(1, Ordering::SeqCst);
    }

    /// 啟動非資料庫狀態偵測；僅在有訂閱者時計算指紋。第一次只建基線，之後有變化才送。
    pub fn spawn_non_db_watch(self: &Arc<Self>, sources: Arc<dyn NonDbSources>) {
        let hub = Arc::clone(self);
        let mut shutdown = self.shutdown_tx.subscribe();
        let handle = tokio::spawn(async move {
            let mut last_status: Option<u64> = None;
            let mut last_brain: Option<u64> = None;
            let mut last_logs: Option<u64> = None;
            let mut ticker = tokio::time::interval(NON_DB_POLL_INTERVAL);
            ticker.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);
            loop {
                tokio::select! {
                    result = shutdown.changed() => {
                        if result.is_err() || *shutdown.borrow() {
                            return;
                        }
                    }
                    _ = ticker.tick() => {
                        if hub.subscriber_count() == 0 {
                            continue;
                        }
                        let status = sources.status_fp().await;
                        match last_status {
                            None => last_status = Some(status),
                            Some(prev) if prev != status => {
                                last_status = Some(status);
                                hub.mark_topic("status");
                            }
                            Some(_) => {}
                        }
                        let brain = sources.brain_fp().await;
                        match last_brain {
                            None => last_brain = Some(brain),
                            Some(prev) if prev != brain => {
                                last_brain = Some(brain);
                                hub.mark_topic("brain");
                            }
                            Some(_) => {}
                        }
                        let logs = sources.logs_fp().await;
                        match last_logs {
                            None => last_logs = Some(logs),
                            Some(prev) if prev != logs => {
                                last_logs = Some(logs);
                                hub.mark_topic("logs");
                            }
                            Some(_) => {}
                        }
                    }
                }
            }
        });
        let previous = self.non_db_handle.lock().unwrap().replace(handle);
        if let Some(previous) = previous {
            previous.abort();
        }
    }

    /// 依資料表名稱標記對應主題（hook 回呼路徑；不可做 I/O）。
    pub fn mark_table(&self, table: &str) {
        for topic in table_topics(table) {
            self.mark_topic(topic);
        }
    }

    /// 標記單一主題為待送並喚醒合併任務。
    pub fn mark_topic(&self, topic: &str) {
        let Some(idx) = topic_index(topic) else {
            return;
        };
        self.pending[idx].store(true, Ordering::SeqCst);
        self.notify.notify_one();
    }

    /// 立即送出主題（略過合併視窗）；供 lagged resync 等路徑使用。
    pub fn publish_now(&self, topic: &str) {
        let _ = self.tx.send(topic.to_string());
    }

    fn take_pending(&self) -> Vec<&'static str> {
        let mut out = Vec::new();
        for (i, flag) in self.pending.iter().enumerate() {
            if flag.swap(false, Ordering::SeqCst) {
                out.push(ALL_TOPICS[i]);
            }
        }
        out
    }

    fn has_pending(&self) -> bool {
        self.pending.iter().any(|f| f.load(Ordering::SeqCst))
    }

    async fn coalesce_loop(self: Arc<Self>, mut shutdown: watch::Receiver<bool>) {
        loop {
            tokio::select! {
                result = shutdown.changed() => {
                    if result.is_err() || *shutdown.borrow() {
                        return;
                    }
                }
                _ = self.notify.notified() => {
                    while self.has_pending() {
                        tokio::select! {
                            result = shutdown.changed() => {
                                if result.is_err() || *shutdown.borrow() {
                                    return;
                                }
                            }
                            _ = tokio::time::sleep(Duration::from_millis(COALESCE_MS)) => {
                                let topics = self.take_pending();
                                for topic in topics {
                                    let _ = self.tx.send(topic.to_string());
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/// 在 sqlx 連線上安裝 update hook；回呼只呼叫 `mark_table`。
pub async fn install_update_hook(
    conn: &mut sqlx::SqliteConnection,
    hub: Arc<EventHub>,
) -> Result<(), sqlx::Error> {
    let mut locked = conn.lock_handle().await?;
    locked.set_update_hook(move |result| {
        hub.mark_table(result.table);
    });
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use sqlx::sqlite::{SqliteConnectOptions, SqliteJournalMode, SqlitePoolOptions};
    use std::collections::HashSet;
    use std::path::PathBuf;
    use std::sync::Weak;
    use std::time::Duration;

    fn temp_db() -> PathBuf {
        let dir = std::env::temp_dir().join(format!("tb-events-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        dir.join("t.db")
    }

    async fn recv_within(
        rx: &mut broadcast::Receiver<String>,
        timeout: Duration,
    ) -> Option<String> {
        match tokio::time::timeout(timeout, rx.recv()).await {
            Ok(Ok(v)) => Some(v),
            _ => None,
        }
    }

    async fn collect_within(
        rx: &mut broadcast::Receiver<String>,
        timeout: Duration,
    ) -> Vec<String> {
        let deadline = tokio::time::Instant::now() + timeout;
        let mut out = Vec::new();
        loop {
            let left = deadline.saturating_duration_since(tokio::time::Instant::now());
            if left.is_zero() {
                break;
            }
            match tokio::time::timeout(left, rx.recv()).await {
                Ok(Ok(v)) => out.push(v),
                _ => break,
            }
        }
        out
    }

    #[test]
    fn table_topics_cover_all_mapped_tables() {
        let expected: &[(&str, &[&str])] = &[
            ("todos", &["todos"]),
            ("todo_types", &["todos"]),
            ("todo_connectors", &["todo-sync"]),
            ("todo_sync_settings", &["todo-sync"]),
            ("todo_sync_links", &["todo-sync"]),
            ("todo_sync_runs", &["todo-sync"]),
            ("schedules", &["schedules"]),
            ("followups", &["schedules"]),
            ("inbox_candidates", &["inbox"]),
            ("inbox_advice_inputs", &["inbox"]),
            ("inbox_advice_messages", &["advice-thread"]),
            ("inbox_advice_batches", &["inbox", "advice-thread"]),
            ("memories", &["memory"]),
            ("projects", &["projects"]),
            ("project_proposals", &["projects"]),
            ("sessions", &["sessions"]),
            ("app_settings", &["settings"]),
            ("agents", &["settings"]),
            ("agent_models", &["settings"]),
            ("chat_allowed", &["settings"]),
            ("inbox_whitelist", &["settings"]),
            ("audit_log", &[]),
            ("doc_downloads", &[]),
        ];
        for (table, topics) in expected {
            assert_eq!(
                table_topics(table),
                *topics,
                "table {table} mapping mismatch"
            );
        }
    }

    #[tokio::test]
    async fn mark_todos_emits_todos_once() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        hub.mark_table("todos");
        let got = recv_within(&mut rx, Duration::from_millis(500)).await;
        assert_eq!(got.as_deref(), Some("todos"));
        let extra = recv_within(&mut rx, Duration::from_millis(100)).await;
        assert!(
            extra.is_none(),
            "expected single todos event, got {extra:?}"
        );
    }

    #[tokio::test]
    async fn burst_within_coalesce_window_emits_once() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        for _ in 0..5 {
            hub.mark_table("todos");
        }
        let events = collect_within(&mut rx, Duration::from_millis(600)).await;
        let todos: Vec<_> = events.into_iter().filter(|e| e == "todos").collect();
        assert_eq!(todos.len(), 1, "expected one merged todos event");
    }

    #[tokio::test]
    async fn audit_log_emits_nothing() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        hub.mark_table("audit_log");
        let got = recv_within(&mut rx, Duration::from_millis(400)).await;
        assert!(got.is_none(), "audit_log must not emit, got {got:?}");
    }

    /// 排空 seed／schema 寫入在 hook 下產生的啟動期事件。
    async fn drain_startup(rx: &mut broadcast::Receiver<String>) {
        let _ = collect_within(rx, Duration::from_millis(500)).await;
    }

    #[tokio::test]
    async fn store_write_todos_emits_via_update_hook() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        let path = temp_db();
        let store = crate::db::store::Store::connect_with_events(&path, Some(Arc::clone(&hub)))
            .await
            .unwrap();
        drain_startup(&mut rx).await;
        sqlx::query("INSERT INTO todos (content, status) VALUES ('from-hook', 'open')")
            .execute(store.pool())
            .await
            .unwrap();
        let got = recv_within(&mut rx, Duration::from_millis(800)).await;
        assert_eq!(got.as_deref(), Some("todos"));
        store.close().await;
    }

    #[tokio::test]
    async fn store_write_audit_log_emits_nothing_via_hook() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        let path = temp_db();
        let store = crate::db::store::Store::connect_with_events(&path, Some(Arc::clone(&hub)))
            .await
            .unwrap();
        drain_startup(&mut rx).await;
        sqlx::query("INSERT INTO audit_log (content) VALUES ('silent')")
            .execute(store.pool())
            .await
            .unwrap();
        let got = recv_within(&mut rx, Duration::from_millis(500)).await;
        assert!(got.is_none(), "audit_log hook must not emit, got {got:?}");
        store.close().await;
    }

    #[tokio::test]
    async fn store_burst_writes_merge_to_one_event() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        let path = temp_db();
        let store = crate::db::store::Store::connect_with_events(&path, Some(Arc::clone(&hub)))
            .await
            .unwrap();
        drain_startup(&mut rx).await;
        for i in 0..5 {
            sqlx::query("INSERT INTO todos (content, status) VALUES (?, 'open')")
                .bind(format!("burst-{i}"))
                .execute(store.pool())
                .await
                .unwrap();
        }
        let events = collect_within(&mut rx, Duration::from_millis(800)).await;
        let todos: Vec<_> = events.into_iter().filter(|e| e == "todos").collect();
        assert_eq!(todos.len(), 1, "burst writes must merge");
        store.close().await;
    }

    #[tokio::test]
    async fn mapped_tables_emit_expected_topics_via_hook() {
        let hub = EventHub::new();
        let mut rx = hub.subscribe();
        let path = temp_db();
        let store = crate::db::store::Store::connect_with_events(&path, Some(Arc::clone(&hub)))
            .await
            .unwrap();
        drain_startup(&mut rx).await;
        let pool = store.pool();

        sqlx::query("INSERT INTO todo_types (name, sort_order) VALUES ('t', 0)")
            .execute(pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO memories (content) VALUES ('m')")
            .execute(pool)
            .await
            .unwrap();
        sqlx::query(
            "INSERT INTO projects (name, path, aliases, writable, description, enabled) \
             VALUES ('p', '/tmp/p', '[]', 0, '', 1)",
        )
        .execute(pool)
        .await
        .unwrap();

        let events: HashSet<String> = collect_within(&mut rx, Duration::from_millis(800))
            .await
            .into_iter()
            .collect();
        assert!(events.contains("todos"), "todo_types → todos: {events:?}");
        assert!(events.contains("memory"), "memories → memory: {events:?}");
        assert!(
            events.contains("projects"),
            "projects → projects: {events:?}"
        );
        store.close().await;
    }

    /// 確認 without events 的 pool 仍可建立（不安裝 hook）。
    #[tokio::test]
    async fn connect_without_events_works() {
        let path = temp_db();
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let _pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(opts)
            .await
            .unwrap();
        let store = crate::db::store::Store::connect(&path).await.unwrap();
        store.close().await;
    }

    struct FakeNonDb {
        status: AtomicUsize,
        brain: AtomicUsize,
        logs: AtomicUsize,
        probes: AtomicUsize,
    }

    impl FakeNonDb {
        fn new(status: usize, brain: usize, logs: usize) -> Arc<Self> {
            Arc::new(Self {
                status: AtomicUsize::new(status),
                brain: AtomicUsize::new(brain),
                logs: AtomicUsize::new(logs),
                probes: AtomicUsize::new(0),
            })
        }
    }

    #[async_trait::async_trait]
    impl NonDbSources for FakeNonDb {
        async fn status_fp(&self) -> u64 {
            self.probes.fetch_add(1, Ordering::SeqCst);
            self.status.load(Ordering::SeqCst) as u64
        }
        async fn brain_fp(&self) -> u64 {
            self.probes.fetch_add(1, Ordering::SeqCst);
            self.brain.load(Ordering::SeqCst) as u64
        }
        async fn logs_fp(&self) -> u64 {
            self.probes.fetch_add(1, Ordering::SeqCst);
            self.logs.load(Ordering::SeqCst) as u64
        }
    }

    #[tokio::test]
    async fn non_db_skips_probe_without_subscribers() {
        let hub = EventHub::new();
        let fake = FakeNonDb::new(1, 1, 1);
        hub.spawn_non_db_watch(fake.clone());
        tokio::time::sleep(Duration::from_millis(1200)).await;
        assert_eq!(
            fake.probes.load(Ordering::SeqCst),
            0,
            "無訂閱者時不得計算指紋"
        );
    }

    #[tokio::test]
    async fn non_db_emits_on_change_not_on_stable() {
        let hub = EventHub::new();
        assert!(hub.try_add_subscriber());
        let mut rx = hub.subscribe();
        let fake = FakeNonDb::new(1, 1, 1);
        hub.spawn_non_db_watch(fake.clone());
        // 第一次 tick 建基線
        tokio::time::sleep(Duration::from_millis(1100)).await;
        let baseline = collect_within(&mut rx, Duration::from_millis(50)).await;
        assert!(baseline.is_empty(), "基線不得送事件: {baseline:?}");
        // 未變化再等一輪
        tokio::time::sleep(Duration::from_millis(1100)).await;
        let stable = collect_within(&mut rx, Duration::from_millis(50)).await;
        assert!(stable.is_empty(), "未變化不得送事件: {stable:?}");
        // 變更 status
        fake.status.store(2, Ordering::SeqCst);
        tokio::time::sleep(Duration::from_millis(1100)).await;
        let events = collect_within(&mut rx, Duration::from_millis(400)).await;
        assert!(
            events.iter().any(|e| e == "status"),
            "status 變化應送出: {events:?}"
        );
        hub.remove_subscriber();
        hub.shutdown_and_join().await;
    }

    #[tokio::test]
    async fn shutdown_stops_background_tasks_and_releases_hub() {
        let hub = EventHub::new();
        let weak: Weak<EventHub> = Arc::downgrade(&hub);
        let fake = FakeNonDb::new(1, 1, 1);
        hub.spawn_non_db_watch(fake);
        assert!(hub.try_add_subscriber());
        hub.mark_table("todos");
        tokio::time::timeout(Duration::from_secs(2), hub.shutdown_and_join())
            .await
            .expect("shutdown_and_join must finish");
        drop(hub);
        assert!(
            weak.upgrade().is_none(),
            "background tasks must not retain EventHub after shutdown"
        );
    }
}
