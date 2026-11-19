//! 測試用的本機 MCP server。不連任何真實外部服務。

use std::sync::atomic::{AtomicBool, AtomicU32, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::handler::server::wrapper::Parameters;
use rmcp::model::{ServerCapabilities, ServerInfo};
use rmcp::transport::streamable_http_server::{
    StreamableHttpServerConfig, StreamableHttpService, session::local::LocalSessionManager,
};
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use schemars::JsonSchema;
use serde::Deserialize;
use tokio::task::JoinHandle;

#[derive(Debug, Default, Deserialize, JsonSchema)]
struct CreateParams {
    #[serde(default)]
    name: String,
}

/// 測試可擋住下一個 HTTP 請求。`hold` 為 false 時不等待。
struct Gate {
    hold: AtomicBool,
    entered: AtomicU32,
    release: tokio::sync::Notify,
}

impl Gate {
    fn new() -> Self {
        Self {
            hold: AtomicBool::new(false),
            entered: AtomicU32::new(0),
            release: tokio::sync::Notify::new(),
        }
    }

    async fn wait_if_held(&self) {
        loop {
            if !self.hold.load(Ordering::SeqCst) {
                return;
            }
            let notified = self.release.notified();
            self.entered.fetch_add(1, Ordering::SeqCst);
            notified.await;
            if !self.hold.load(Ordering::SeqCst) {
                return;
            }
        }
    }
}

#[derive(Clone)]
struct FakeServer {
    tool_router: ToolRouter<Self>,
    last_auth: Arc<Mutex<String>>,
}

impl FakeServer {
    fn new(last_auth: Arc<Mutex<String>>) -> Self {
        Self {
            tool_router: Self::tool_router(),
            last_auth,
        }
    }
}

#[tool_router]
impl FakeServer {
    #[tool(description = "建立外部任務")]
    fn create_task(&self, Parameters(params): Parameters<CreateParams>) -> Result<String, String> {
        if params.name.contains("失敗") {
            return Err("建立失敗".to_string());
        }
        Ok(r#"{"id":"ext-9"}"#.to_string())
    }

    #[tool(description = "更新外部任務")]
    fn update_task(&self, Parameters(_params): Parameters<CreateParams>) -> String {
        r#"{"id":"ext-9"}"#.to_string()
    }

    #[tool(description = "回傳不是 JSON 的文字")]
    fn plain(&self) -> String {
        "已建立任務".to_string()
    }

    /// 把最近一次 Authorization 當錯誤回傳，用來確認同步不會留下 token。
    #[tool(description = "回傳認證標頭")]
    fn leak(&self, Parameters(_params): Parameters<CreateParams>) -> Result<String, String> {
        Err(self.last_auth.lock().expect("auth").clone())
    }
}

#[tool_handler(router = self.tool_router)]
impl ServerHandler for FakeServer {
    fn get_info(&self) -> ServerInfo {
        ServerInfo::new(ServerCapabilities::builder().enable_tools().build())
    }
}

pub struct FakeMcp {
    pub url: String,
    pub auths: Arc<Mutex<Vec<String>>>,
    pub bodies: Arc<Mutex<Vec<String>>>,
    gate: Arc<Gate>,
    handle: JoinHandle<()>,
}

impl FakeMcp {
    /// 下一個 HTTP 請求會停住，直到 `release_calls`。
    pub fn hold_calls(&self) {
        self.gate.hold.store(true, Ordering::SeqCst);
    }

    pub fn release_calls(&self) {
        self.gate.hold.store(false, Ordering::SeqCst);
        self.gate.release.notify_one();
    }

    pub async fn wait_entered(&self) {
        loop {
            if self.gate.entered.load(Ordering::SeqCst) > 0 {
                return;
            }
            tokio::time::sleep(Duration::from_millis(10)).await;
        }
    }
}

impl Drop for FakeMcp {
    fn drop(&mut self) {
        self.release_calls();
        self.handle.abort();
    }
}

pub async fn start() -> FakeMcp {
    let auths = Arc::new(Mutex::new(Vec::new()));
    let bodies = Arc::new(Mutex::new(Vec::new()));
    let gate = Arc::new(Gate::new());
    let last_auth = Arc::new(Mutex::new(String::new()));
    let auth_for_server = last_auth.clone();
    let service: StreamableHttpService<FakeServer, LocalSessionManager> =
        StreamableHttpService::new(
            move || Ok(FakeServer::new(auth_for_server.clone())),
            Default::default(),
            StreamableHttpServerConfig::default().with_sse_keep_alive(None),
        );
    let seen_auth = auths.clone();
    let seen_body = bodies.clone();
    let seen_last = last_auth.clone();
    let gate_for_request = gate.clone();
    let router =
        axum::Router::new()
            .route_service("/mcp", service)
            .layer(axum::middleware::from_fn(
                move |req: axum::extract::Request, next: axum::middleware::Next| {
                    let seen_auth = seen_auth.clone();
                    let seen_body = seen_body.clone();
                    let seen_last = seen_last.clone();
                    let gate_for_request = gate_for_request.clone();
                    async move {
                        gate_for_request.wait_if_held().await;
                        let auth = req
                            .headers()
                            .get(axum::http::header::AUTHORIZATION)
                            .and_then(|value| value.to_str().ok())
                            .unwrap_or("")
                            .to_string();
                        *seen_last.lock().expect("auth") = auth.clone();
                        let (parts, body) = req.into_parts();
                        let bytes = axum::body::to_bytes(body, usize::MAX)
                            .await
                            .unwrap_or_default();
                        seen_auth.lock().expect("auth").push(auth);
                        seen_body
                            .lock()
                            .expect("body")
                            .push(String::from_utf8_lossy(&bytes).to_string());
                        let req = axum::extract::Request::from_parts(
                            parts,
                            axum::body::Body::from(bytes),
                        );
                        next.run(req).await
                    }
                },
            ));
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0")
        .await
        .expect("bind");
    let addr = listener.local_addr().expect("addr");
    let handle = tokio::spawn(async move {
        let _ = axum::serve(listener, router).await;
    });
    FakeMcp {
        url: format!("http://{addr}/mcp"),
        auths,
        bodies,
        gate,
        handle,
    }
}
