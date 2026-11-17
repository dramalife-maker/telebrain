//! 測試用的本機 MCP server。不連任何真實外部服務。

use std::sync::{Arc, Mutex};

use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::model::{ServerCapabilities, ServerInfo};
use rmcp::transport::streamable_http_server::{
    StreamableHttpServerConfig, StreamableHttpService, session::local::LocalSessionManager,
};
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use tokio::task::JoinHandle;

#[derive(Clone)]
struct FakeServer {
    tool_router: ToolRouter<Self>,
}

impl FakeServer {
    fn new() -> Self {
        Self {
            tool_router: Self::tool_router(),
        }
    }
}

#[tool_router]
impl FakeServer {
    #[tool(description = "建立外部任務")]
    fn create_task(&self) -> String {
        r#"{"id":"ext-9"}"#.to_string()
    }

    #[tool(description = "回傳不是 JSON 的文字")]
    fn plain(&self) -> String {
        "已建立任務".to_string()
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
    handle: JoinHandle<()>,
}

impl Drop for FakeMcp {
    fn drop(&mut self) {
        self.handle.abort();
    }
}

pub async fn start() -> FakeMcp {
    let auths = Arc::new(Mutex::new(Vec::new()));
    let bodies = Arc::new(Mutex::new(Vec::new()));
    let service: StreamableHttpService<FakeServer, LocalSessionManager> =
        StreamableHttpService::new(
            || Ok(FakeServer::new()),
            Default::default(),
            StreamableHttpServerConfig::default().with_sse_keep_alive(None),
        );
    let seen_auth = auths.clone();
    let seen_body = bodies.clone();
    let router =
        axum::Router::new()
            .route_service("/mcp", service)
            .layer(axum::middleware::from_fn(
                move |req: axum::extract::Request, next: axum::middleware::Next| {
                    let seen_auth = seen_auth.clone();
                    let seen_body = seen_body.clone();
                    async move {
                        let auth = req
                            .headers()
                            .get(axum::http::header::AUTHORIZATION)
                            .and_then(|value| value.to_str().ok())
                            .unwrap_or("")
                            .to_string();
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
        handle,
    }
}
