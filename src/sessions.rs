//! (chat_id, thread_id) → ACP session 登記表（主 process 記憶體，不持久化）。
//!
//! 對應 Python 版 `sessions.py`。slot 用 `Arc` 共享：`handle()` 持有 lock
//! 進行一輪 prompt 時，事件回呼（背景 task）要能同時把串流文字塞進
//! `stream_buf`，兩邊看到的是同一個 slot。

use std::collections::HashMap;
use std::sync::Mutex as StdMutex;
use std::time::Instant;

use tokio::sync::Mutex as AsyncMutex;

use crate::agents::base::AgentSession;
use crate::placeholder_status::LiveStatusHandle;

pub type SessionKey = (String, Option<String>);

/// 登記表中一筆存活 session。
pub struct SessionSlot {
    pub session: Box<dyn AgentSession>,
    /// 開 session 時的工作目錄（專案 path 或 brain workdir）。
    pub cwd: String,
    pub opened_at: Instant,
    /// 一輪 handle() 進行期間持有；`is_busy` 靠 `try_lock` 判斷。
    pub lock: AsyncMutex<()>,
    /// handle() 進行中才為 Some；收集本輪 agent_message_chunk。
    pub stream_buf: StdMutex<Option<Vec<String>>>,
    /// chat 觸發輪次的 live-status 編輯器；prompt 結束後清掉。
    pub live_status: StdMutex<Option<std::sync::Arc<LiveStatusHandle>>>,
}

impl SessionSlot {
    fn new(session: Box<dyn AgentSession>, cwd: String) -> Self {
        Self {
            session,
            cwd,
            opened_at: Instant::now(),
            lock: AsyncMutex::new(()),
            stream_buf: StdMutex::new(None),
            live_status: StdMutex::new(None),
        }
    }
}

/// 以 (chat_id, thread_id) 為 key；thread_id=None 代表一般對話。
pub struct SessionRegistry {
    slots: AsyncMutex<HashMap<SessionKey, std::sync::Arc<SessionSlot>>>,
}

impl SessionRegistry {
    pub fn new() -> Self {
        Self {
            slots: AsyncMutex::new(HashMap::new()),
        }
    }

    fn key(chat_id: &str, thread_id: Option<&str>) -> SessionKey {
        (chat_id.to_string(), thread_id.map(str::to_string))
    }

    pub async fn get(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
    ) -> Option<std::sync::Arc<SessionSlot>> {
        self.slots
            .lock()
            .await
            .get(&Self::key(chat_id, thread_id))
            .cloned()
    }

    pub async fn put(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        session: Box<dyn AgentSession>,
        cwd: String,
    ) -> std::sync::Arc<SessionSlot> {
        let slot = std::sync::Arc::new(SessionSlot::new(session, cwd));
        self.slots
            .lock()
            .await
            .insert(Self::key(chat_id, thread_id), slot.clone());
        slot
    }

    pub async fn remove(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
    ) -> Option<std::sync::Arc<SessionSlot>> {
        self.slots
            .lock()
            .await
            .remove(&Self::key(chat_id, thread_id))
    }

    pub async fn contains(&self, chat_id: &str, thread_id: Option<&str>) -> bool {
        self.slots
            .lock()
            .await
            .contains_key(&Self::key(chat_id, thread_id))
    }

    pub async fn len(&self) -> usize {
        self.slots.lock().await.len()
    }

    pub async fn is_empty(&self) -> bool {
        self.len().await == 0
    }

    pub async fn keys(&self) -> Vec<SessionKey> {
        self.slots.lock().await.keys().cloned().collect()
    }
}

impl Default for SessionRegistry {
    fn default() -> Self {
        Self::new()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::agents::base::{AgentResult, Finished};
    use async_trait::async_trait;

    struct FakeSession(&'static str);

    #[async_trait]
    impl AgentSession for FakeSession {
        fn session_id(&self) -> &str {
            self.0
        }
        async fn prompt(&self, _text: &str) -> AgentResult<Finished> {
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

    #[tokio::test]
    async fn put_後可以用同一把_key_取回() {
        let registry = SessionRegistry::new();
        registry
            .put(
                "chat1",
                Some("t1"),
                Box::new(FakeSession("s1")),
                "/tmp".into(),
            )
            .await;
        let slot = registry.get("chat1", Some("t1")).await.unwrap();
        assert_eq!(slot.session.session_id(), "s1");
        assert_eq!(slot.cwd, "/tmp");
    }

    #[tokio::test]
    async fn thread_id_為_none_與_some_是不同_key() {
        let registry = SessionRegistry::new();
        registry
            .put("chat1", None, Box::new(FakeSession("general")), "/a".into())
            .await;
        registry
            .put(
                "chat1",
                Some("t1"),
                Box::new(FakeSession("thread")),
                "/b".into(),
            )
            .await;
        assert_eq!(
            registry
                .get("chat1", None)
                .await
                .unwrap()
                .session
                .session_id(),
            "general"
        );
        assert_eq!(
            registry
                .get("chat1", Some("t1"))
                .await
                .unwrap()
                .session
                .session_id(),
            "thread"
        );
    }

    #[tokio::test]
    async fn remove_後查不到且回傳被移除的_slot() {
        let registry = SessionRegistry::new();
        registry
            .put("chat1", None, Box::new(FakeSession("s1")), "/tmp".into())
            .await;
        let removed = registry.remove("chat1", None).await;
        assert!(removed.is_some());
        assert!(registry.get("chat1", None).await.is_none());
    }

    #[tokio::test]
    async fn 查無時_get_與_remove_回_none() {
        let registry = SessionRegistry::new();
        assert!(registry.get("chat1", None).await.is_none());
        assert!(registry.remove("chat1", None).await.is_none());
    }

    #[tokio::test]
    async fn contains_與_len_反映登記表狀態() {
        let registry = SessionRegistry::new();
        assert!(registry.is_empty().await);
        registry
            .put("chat1", None, Box::new(FakeSession("s1")), "/tmp".into())
            .await;
        assert!(registry.contains("chat1", None).await);
        assert_eq!(registry.len().await, 1);
        registry.remove("chat1", None).await;
        assert!(registry.is_empty().await);
    }

    #[tokio::test]
    async fn stream_buf_可以在_lock_期間累積再清空() {
        let registry = SessionRegistry::new();
        let slot = registry
            .put("chat1", None, Box::new(FakeSession("s1")), "/tmp".into())
            .await;
        let _guard = slot.lock.lock().await;
        *slot.stream_buf.lock().unwrap() = Some(Vec::new());
        slot.stream_buf
            .lock()
            .unwrap()
            .as_mut()
            .unwrap()
            .push("hi".to_string());
        let joined: String = slot.stream_buf.lock().unwrap().take().unwrap().join("");
        assert_eq!(joined, "hi");
    }
}
