//! 把內建工具用 MCP 掛出去。
//!
//! 對應 Python 版 `mcp/server.py`。Python 版把 MCP server 開成獨立子行程
//! （`python -m telebrain.mcp`），主要是因為 MCP SDK 的工具函式是同步的，
//! 需要獨立行程/thread 跑 uvicorn；`rmcp` 原生 async，這裡直接把它跑成主
//! 行程裡的一個 tokio task（見 `main.rs`），不用再管子行程的收尾。
//!
//! 三道防線，缺一不可：
//!   1. 綁 127.0.0.1（呼叫端決定；預設 `config.mcp.host`）
//!   2. 每個請求驗 bearer token（固定時間比較）
//!   3. 擋掉帶 Origin 標頭的請求——防 DNS rebinding，正常的 MCP client 不會帶

use std::sync::Arc;
use std::time::Duration;

use axum::extract::{Query, Request, State};
use axum::http::{StatusCode, header};
use axum::middleware::{self, Next};
use axum::response::{IntoResponse, Response};
use axum::routing::get;
use axum::{Json, Router};
use rmcp::transport::streamable_http_server::session::SessionStore;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::transport::streamable_http_server::{StreamableHttpServerConfig, StreamableHttpService};
use serde::Deserialize;
use serde_json::json;

use super::relay::{RELAY_PATH, ReplyRelay, normalize_thread_id};
use super::session_store::InMemorySessionStore;
use super::tools::Tools;

#[derive(Clone)]
struct AppState {
    token: Arc<str>,
    relay: Arc<ReplyRelay>,
}

/// rmcp `SessionConfig::keep_alive`：worker turn 可能長時間只用其他 MCP。
const MCP_SESSION_KEEP_ALIVE: Duration = Duration::from_secs(24 * 3600);

fn mcp_session_manager() -> Arc<LocalSessionManager> {
    let mut manager = LocalSessionManager::default();
    manager.session_config.keep_alive = Some(MCP_SESSION_KEEP_ALIVE);
    Arc::new(manager)
}

fn mcp_server_config(session_store: Arc<dyn SessionStore>) -> StreamableHttpServerConfig {
    let mut config = StreamableHttpServerConfig::default();
    config.session_store = Some(session_store);
    config
}

pub fn build_router(tools: Tools, relay: Arc<ReplyRelay>, token: &str) -> Router {
    let session_store: Arc<dyn SessionStore> = Arc::new(InMemorySessionStore::new());
    let mcp_service = StreamableHttpService::new(
        move || Ok(tools.clone()),
        mcp_session_manager(),
        mcp_server_config(session_store),
    );
    let state = AppState {
        token: Arc::from(token),
        relay,
    };
    Router::new()
        .route_service("/mcp", mcp_service)
        .route(RELAY_PATH, get(relay_handler))
        .layer(middleware::from_fn_with_state(
            state.clone(),
            auth_middleware,
        ))
        .with_state(state)
}

pub async fn serve(router: Router, host: String, port: u16) -> anyhow::Result<()> {
    let listener = tokio::net::TcpListener::bind((host.as_str(), port)).await?;
    serve_on(listener, router).await
}

/// 用呼叫端已經 bind 好的 listener 起 server；呼叫端因此能在 bind 那一刻
/// 就拿到具體錯誤（含 port 號），不必等 `serve` 內部 bind 失敗才知道。
pub async fn serve_on(listener: tokio::net::TcpListener, router: Router) -> anyhow::Result<()> {
    axum::serve(listener, router).await?;
    Ok(())
}

async fn auth_middleware(State(state): State<AppState>, req: Request, next: Next) -> Response {
    if req.headers().contains_key(header::ORIGIN) {
        tracing::warn!(origin = ?req.headers().get(header::ORIGIN), "擋下帶 Origin 的請求");
        return (StatusCode::FORBIDDEN, "不接受帶 Origin 的請求").into_response();
    }
    let expected = format!("Bearer {}", state.token);
    let got = req
        .headers()
        .get(header::AUTHORIZATION)
        .and_then(|v| v.to_str().ok())
        .unwrap_or("");
    if !constant_time_eq(got.as_bytes(), expected.as_bytes()) {
        tracing::warn!(path = %req.uri().path(), "擋下沒有正確 token 的請求");
        return (StatusCode::UNAUTHORIZED, "unauthorized").into_response();
    }
    next.run(req).await
}

fn constant_time_eq(a: &[u8], b: &[u8]) -> bool {
    if a.len() != b.len() {
        return false;
    }
    let mut diff = 0u8;
    for (x, y) in a.iter().zip(b.iter()) {
        diff |= x ^ y;
    }
    diff == 0
}

#[derive(Debug, Deserialize)]
struct RelayQuery {
    chat_id: Option<String>,
    thread_id: Option<String>,
}

/// `GET /internal/reply-relay?chat_id=&thread_id=` → pop 一筆待送回覆。
async fn relay_handler(
    State(state): State<AppState>,
    Query(params): Query<RelayQuery>,
) -> Response {
    let Some(chat_id) = params.chat_id.filter(|s| !s.is_empty()) else {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({"error": "chat_id_required"})),
        )
            .into_response();
    };
    let thread_id = normalize_thread_id(params.thread_id.as_deref());
    match state.relay.pop(&chat_id, thread_id.as_deref()) {
        Some(reply) => {
            let files: Vec<_> = reply
                .files
                .iter()
                .map(|f| json!({"path": f.path, "caption": f.caption}))
                .collect();
            Json(json!({"text": reply.text, "format": reply.format, "files": files}))
                .into_response()
        }
        None => (
            StatusCode::NOT_FOUND,
            Json(json!({"error": "no_pending_reply"})),
        )
            .into_response(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use axum::body::Body;
    use axum::http::{Request, StatusCode, header};
    use tower::ServiceExt;

    use crate::db::store::Store;
    use crate::db::userdata::UserDataStore;
    use crate::mcp::relay::ReplyRelay;

    #[test]
    fn constant_time_eq_長度不同一律不等() {
        assert!(!constant_time_eq(b"abc", b"ab"));
    }

    #[test]
    fn constant_time_eq_內容相同才相等() {
        assert!(constant_time_eq(b"secret", b"secret"));
        assert!(!constant_time_eq(b"secret", b"wrongo"));
    }

    #[test]
    fn mcp_session_keep_alive_長於_rmcp_預設() {
        assert!(MCP_SESSION_KEEP_ALIVE > Duration::from_secs(300));
    }

    fn build_mcp_test_stack(
        tools: Tools,
        relay: Arc<ReplyRelay>,
        token: &str,
    ) -> (Router, Arc<LocalSessionManager>) {
        let session_store: Arc<dyn SessionStore> = Arc::new(InMemorySessionStore::new());
        let session_manager = mcp_session_manager();
        let mcp_service = StreamableHttpService::new(
            move || Ok(tools.clone()),
            session_manager.clone(),
            mcp_server_config(session_store),
        );
        let state = AppState {
            token: Arc::from(token),
            relay,
        };
        let router = Router::new()
            .route_service("/mcp", mcp_service)
            .route(RELAY_PATH, get(relay_handler))
            .layer(middleware::from_fn_with_state(
                state.clone(),
                auth_middleware,
            ))
            .with_state(state);
        (router, session_manager)
    }

    async fn test_tools(dir: &std::path::Path) -> (Tools, Arc<ReplyRelay>) {
        let relay = Arc::new(ReplyRelay::new());
        let tools = Tools::new(
            Arc::new(UserDataStore::new(
                Store::connect(dir.join("t.db"))
                    .await
                    .unwrap()
                    .pool()
                    .clone(),
            )),
            vec![],
            "Asia/Taipei".into(),
            relay.clone(),
            None,
            -100,
            None,
            None,
            dir.to_path_buf(),
            None,
        );
        (tools, relay)
    }

    /// in-memory session 被清掉後，同一 session id 仍可 restore 並呼叫工具。
    #[tokio::test]
    async fn stale_mcp_session_id_restore_後_tools_call_成功() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-mcp-restore-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let (tools, relay) = test_tools(&dir).await;
        let (router, session_manager) = build_mcp_test_stack(tools, relay, "tok");
        let listener = tokio::net::TcpListener::bind(("127.0.0.1", 0))
            .await
            .unwrap();
        let addr = listener.local_addr().unwrap();
        tokio::spawn(async move {
            axum::serve(listener, router).await.unwrap();
        });

        let client = reqwest::Client::new();
        let base = format!("http://{addr}");
        let init_body = serde_json::json!({
            "jsonrpc": "2.0",
            "id": 1,
            "method": "initialize",
            "params": {
                "protocolVersion": "2025-03-26",
                "capabilities": {},
                "clientInfo": {"name": "restore-test", "version": "0.1"}
            }
        });
        let resp = client
            .post(format!("{base}/mcp"))
            .bearer_auth("tok")
            .header("Accept", "application/json, text/event-stream")
            .json(&init_body)
            .send()
            .await
            .unwrap();
        assert!(resp.status().is_success());
        let session_id = resp
            .headers()
            .get("mcp-session-id")
            .unwrap()
            .to_str()
            .unwrap()
            .to_string();

        session_manager.sessions.write().await.clear();

        let call_body = serde_json::json!({
            "jsonrpc": "2.0",
            "id": 2,
            "method": "tools/call",
            "params": {
                "name": "send_message",
                "arguments": {"chat_id": "c1", "text": "after restore"}
            }
        });
        let resp = client
            .post(format!("{base}/mcp"))
            .bearer_auth("tok")
            .header("Accept", "application/json, text/event-stream")
            .header("Mcp-Session-Id", &session_id)
            .json(&call_body)
            .send()
            .await
            .unwrap();
        assert!(
            resp.status().is_success(),
            "restore 後 tools/call 應成功，status={}",
            resp.status()
        );
        let body = resp.text().await.unwrap();
        assert!(body.contains("已排入回覆"), "body={body}");
    }

    #[tokio::test]
    async fn relay_pop_json_含_files() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-relay-json-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let relay = Arc::new(ReplyRelay::new());
        relay.append_file("c1", None, "/proj/out.pdf", "附檔");
        relay.put("c1", None, "說明", "plain");
        let tools = Tools::new(
            Arc::new(UserDataStore::new(
                Store::connect(dir.join("t.db"))
                    .await
                    .unwrap()
                    .pool()
                    .clone(),
            )),
            vec![],
            "Asia/Taipei".into(),
            relay.clone(),
            None,
            -100,
            None,
            None,
            dir.clone(),
            None,
        );
        let router = build_router(tools, relay, "tok");
        let resp = router
            .oneshot(
                Request::builder()
                    .uri("/internal/reply-relay?chat_id=c1")
                    .header(header::AUTHORIZATION, "Bearer tok")
                    .body(Body::empty())
                    .unwrap(),
            )
            .await
            .unwrap();
        assert_eq!(resp.status(), StatusCode::OK);
        let body = axum::body::to_bytes(resp.into_body(), usize::MAX)
            .await
            .unwrap();
        let json: serde_json::Value = serde_json::from_slice(&body).unwrap();
        assert_eq!(json["text"], "說明");
        assert_eq!(json["files"][0]["path"], "/proj/out.pdf");
        assert_eq!(json["files"][0]["caption"], "附檔");
    }
}
