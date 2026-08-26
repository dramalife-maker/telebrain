//! 佔位訊息粗粒度 live-status：相位文案、無活動升級、edit 節流。

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use crate::agents::base::AgentEvent;
use crate::chat::{ChatAdapter, MessageFormat};

pub const IDLE_HINT_SECS: u64 = 15;
pub const STUCK_HINT_SECS: u64 = 300;
pub const EDIT_MIN_INTERVAL: Duration = Duration::from_secs(2);

pub const LABEL_INITIAL: &str = "…";
pub const LABEL_THINKING: &str = "思考中…";
pub const LABEL_TOOLING: &str = "執行工具中…";
pub const LABEL_STILL_WORKING: &str = "仍在處理…";
pub const LABEL_MAYBE_STUCK: &str = "可能卡住，若太久可再傳一則或稍後重試";

/// 與 permission-bypass-mode 狀態列一致的可見 bypass 標記。
pub const BYPASS_PREFIX: &str = "⚠️ Bypass · ";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum Phase {
    Initial,
    Thinking,
    Tooling,
    StillWorking,
    MaybeStuck,
}

impl Phase {
    fn label(self) -> &'static str {
        match self {
            Phase::Initial => LABEL_INITIAL,
            Phase::Thinking => LABEL_THINKING,
            Phase::Tooling => LABEL_TOOLING,
            Phase::StillWorking => LABEL_STILL_WORKING,
            Phase::MaybeStuck => LABEL_MAYBE_STUCK,
        }
    }
}

/// 純狀態機：回傳應送出的完整狀態字（含 optional bypass 前綴）；不呼叫 cancel。
pub struct PlaceholderStatusMachine {
    phase: Phase,
    last_activity: Instant,
    last_edit_at: Option<Instant>,
    last_sent: String,
    pending: Option<String>,
    bypass_prefix: String,
    /// 測試用：進入 maybe_stuck 時遞增；正式路徑應永遠為 0（不 cancel）。
    pub cancel_calls: u32,
}

impl PlaceholderStatusMachine {
    pub fn new(now: Instant, bypass: bool) -> Self {
        let bypass_prefix = if bypass {
            BYPASS_PREFIX.to_string()
        } else {
            String::new()
        };
        let last_sent = format!("{bypass_prefix}{LABEL_INITIAL}");
        Self {
            phase: Phase::Initial,
            last_activity: now,
            last_edit_at: None,
            last_sent,
            pending: None,
            bypass_prefix,
            cancel_calls: 0,
        }
    }

    fn render(&self) -> String {
        format!("{}{}", self.bypass_prefix, self.phase.label())
    }

    fn try_emit(&mut self, desired: String, now: Instant) -> Option<String> {
        if desired == self.last_sent {
            self.pending = None;
            return None;
        }
        let throttled = self
            .last_edit_at
            .is_some_and(|t| now.duration_since(t) < EDIT_MIN_INTERVAL);
        if throttled {
            self.pending = Some(desired);
            return None;
        }
        self.last_edit_at = Some(now);
        self.last_sent = desired.clone();
        self.pending = None;
        Some(desired)
    }

    fn flush_pending(&mut self, now: Instant) -> Option<String> {
        let Some(desired) = self.pending.clone() else {
            return None;
        };
        self.try_emit(desired, now)
    }

    /// 活動事件更新相位；回傳本次應 edit 的完整文案（若有）。
    pub fn on_event(&mut self, event: &AgentEvent, now: Instant) -> Option<String> {
        match event {
            AgentEvent::ThoughtChunk => {
                self.phase = Phase::Thinking;
                self.last_activity = now;
                let text = self.render();
                self.try_emit(text, now).or_else(|| self.flush_pending(now))
            }
            AgentEvent::ToolEvent { .. } => {
                self.phase = Phase::Tooling;
                self.last_activity = now;
                let text = self.render();
                self.try_emit(text, now).or_else(|| self.flush_pending(now))
            }
            AgentEvent::TextChunk { text } if !text.is_empty() => {
                self.last_activity = now;
                self.flush_pending(now)
            }
            AgentEvent::TextChunk { .. } => self.flush_pending(now),
        }
    }

    /// 無活動心跳：依 idle 門檻升級相位。不呼叫 cancel。
    pub fn on_tick(&mut self, now: Instant) -> Option<String> {
        let idle = now.duration_since(self.last_activity);
        if idle >= Duration::from_secs(STUCK_HINT_SECS) {
            if self.phase != Phase::MaybeStuck {
                self.phase = Phase::MaybeStuck;
                // cancel_calls 刻意不遞增：長靜默只提示。
                let text = self.render();
                return self.try_emit(text, now).or_else(|| self.flush_pending(now));
            }
        } else if idle >= Duration::from_secs(IDLE_HINT_SECS)
            && !matches!(self.phase, Phase::StillWorking | Phase::MaybeStuck)
        {
            self.phase = Phase::StillWorking;
            let text = self.render();
            return self.try_emit(text, now).or_else(|| self.flush_pending(now));
        }
        self.flush_pending(now)
    }

    pub fn last_sent(&self) -> &str {
        &self.last_sent
    }
}

/// 綁定一則佔位訊息的 live-status：EventSink 驅動 + 無活動心跳。
pub struct LiveStatusHandle {
    machine: Mutex<PlaceholderStatusMachine>,
    chat: Arc<dyn ChatAdapter>,
    chat_id: String,
    message_id: String,
    stopped: AtomicBool,
}

impl LiveStatusHandle {
    pub fn start(
        chat: Arc<dyn ChatAdapter>,
        chat_id: impl Into<String>,
        message_id: impl Into<String>,
        bypass: bool,
    ) -> Arc<Self> {
        let now = Instant::now();
        let handle = Arc::new(Self {
            machine: Mutex::new(PlaceholderStatusMachine::new(now, bypass)),
            chat,
            chat_id: chat_id.into(),
            message_id: message_id.into(),
            stopped: AtomicBool::new(false),
        });
        handle.spawn_idle_watch();
        handle
    }

    fn spawn_idle_watch(self: &Arc<Self>) {
        let this = Arc::clone(self);
        tokio::spawn(async move {
            let mut ticker = tokio::time::interval(Duration::from_secs(1));
            ticker.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);
            loop {
                ticker.tick().await;
                if this.stopped.load(Ordering::SeqCst) {
                    break;
                }
                let text = {
                    let mut m = this.machine.lock().unwrap();
                    m.on_tick(Instant::now())
                };
                if let Some(text) = text {
                    this.apply_edit(&text).await;
                }
            }
        });
    }

    pub async fn on_agent_event(&self, event: &AgentEvent) {
        if self.stopped.load(Ordering::SeqCst) {
            return;
        }
        let text = {
            let mut m = self.machine.lock().unwrap();
            m.on_event(event, Instant::now())
        };
        if let Some(text) = text {
            self.apply_edit(&text).await;
        }
    }

    /// 停止心跳；之後事件與 tick 不再 edit。
    pub fn stop(&self) {
        self.stopped.store(true, Ordering::SeqCst);
    }

    async fn apply_edit(&self, text: &str) {
        if self.stopped.load(Ordering::SeqCst) {
            return;
        }
        if let Err(err) = self
            .chat
            .edit(
                &self.chat_id,
                &self.message_id,
                text,
                MessageFormat::Plain,
            )
            .await
        {
            tracing::warn!(?err, "live-status 佔位 edit 失敗");
        }
    }

    pub fn message_id(&self) -> &str {
        &self.message_id
    }
}

/// 初始佔位文案（含 optional bypass 前綴）。
pub fn initial_placeholder_text(bypass: bool) -> String {
    if bypass {
        format!("{BYPASS_PREFIX}{LABEL_INITIAL}")
    } else {
        LABEL_INITIAL.to_string()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::Duration;

    fn t0() -> Instant {
        Instant::now()
    }

    #[test]
    fn thought_event_updates_to_thinking_label() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let edited = m.on_event(&AgentEvent::ThoughtChunk, t + Duration::from_secs(3));
        assert_eq!(edited.as_deref(), Some(LABEL_THINKING));
    }

    #[test]
    fn tool_event_updates_to_tooling_without_tool_name() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let event = AgentEvent::ToolEvent {
            kind: "other".into(),
            title: "mcp__telebrain__mytodo_add".into(),
            command: None,
        };
        let edited = m
            .on_event(&event, t + Duration::from_secs(3))
            .expect("應 edit");
        assert_eq!(edited, LABEL_TOOLING);
        assert!(!edited.contains("mytodo_add"));
    }

    #[test]
    fn fifteen_seconds_idle_shows_still_working() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let edited = m.on_tick(t + Duration::from_secs(IDLE_HINT_SECS));
        assert_eq!(edited.as_deref(), Some(LABEL_STILL_WORKING));
    }

    #[test]
    fn five_minutes_idle_shows_maybe_stuck_without_cancel() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let edited = m.on_tick(t + Duration::from_secs(STUCK_HINT_SECS));
        assert_eq!(edited.as_deref(), Some(LABEL_MAYBE_STUCK));
        assert_eq!(m.cancel_calls, 0);
    }

    #[test]
    fn activity_after_idle_returns_to_activity_label() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let _ = m.on_tick(t + Duration::from_secs(IDLE_HINT_SECS));
        assert_eq!(m.last_sent(), LABEL_STILL_WORKING);

        let tool = AgentEvent::ToolEvent {
            kind: "other".into(),
            title: "mcp__telebrain__mytodo_add".into(),
            command: None,
        };
        let edited = m.on_event(&tool, t + Duration::from_secs(IDLE_HINT_SECS + 3));
        assert_eq!(edited.as_deref(), Some(LABEL_TOOLING));
    }

    #[test]
    fn stuck_then_thought_returns_to_thinking() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let _ = m.on_tick(t + Duration::from_secs(STUCK_HINT_SECS));
        assert_eq!(m.last_sent(), LABEL_MAYBE_STUCK);
        let edited = m.on_event(
            &AgentEvent::ThoughtChunk,
            t + Duration::from_secs(STUCK_HINT_SECS + 3),
        );
        assert_eq!(edited.as_deref(), Some(LABEL_THINKING));
        assert_eq!(m.cancel_calls, 0);
    }

    #[test]
    fn stuck_then_tool_returns_to_tooling() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let _ = m.on_tick(t + Duration::from_secs(STUCK_HINT_SECS));
        let tool = AgentEvent::ToolEvent {
            kind: "other".into(),
            title: "x".into(),
            command: None,
        };
        let edited = m.on_event(&tool, t + Duration::from_secs(STUCK_HINT_SECS + 3));
        assert_eq!(edited.as_deref(), Some(LABEL_TOOLING));
    }

    #[test]
    fn identical_status_text_is_not_re_edited() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let _ = m.on_event(&AgentEvent::ThoughtChunk, t + Duration::from_secs(3));
        let again = m.on_event(&AgentEvent::ThoughtChunk, t + Duration::from_secs(6));
        assert_eq!(again, None);
    }

    #[test]
    fn rapid_events_are_throttled_within_two_seconds() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, false);
        let first = m.on_event(&AgentEvent::ThoughtChunk, t + Duration::from_millis(2100));
        assert_eq!(first.as_deref(), Some(LABEL_THINKING));

        let tool = AgentEvent::ToolEvent {
            kind: "other".into(),
            title: "mcp__telebrain__mytodo_add".into(),
            command: None,
        };
        let second = m.on_event(&tool, t + Duration::from_millis(2500));
        assert_eq!(second, None, "2s 視窗內不得再 edit");

        let flushed = m.on_tick(t + Duration::from_millis(4200));
        assert_eq!(flushed.as_deref(), Some(LABEL_TOOLING));
    }

    #[test]
    fn bypass_on_時_thinking_文案帶前綴() {
        let t = t0();
        let mut m = PlaceholderStatusMachine::new(t, true);
        assert!(m.last_sent().starts_with(BYPASS_PREFIX));
        let edited = m
            .on_event(&AgentEvent::ThoughtChunk, t + Duration::from_secs(3))
            .expect("應 edit");
        assert!(
            edited.starts_with(BYPASS_PREFIX),
            "live-status 相位字串須以 bypass marker 開頭，得到 {edited:?}"
        );
        assert!(edited.ends_with(LABEL_THINKING));
    }
}
