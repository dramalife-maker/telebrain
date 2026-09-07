//! M6 手動驗收：起 MCP server，用真的 HTTP 請求打 /mcp 初始化 + 呼叫一個工具，
//! 並確認三道防線（沒帶 token／帶 Origin／查 relay）都如預期運作。
//!
//! 用法：cargo run --example mcp_smoke

use std::sync::Arc;

use telebrain::db::store::Store;
use telebrain::db::userdata::UserDataStore;
use telebrain::mcp::relay::ReplyRelay;
use telebrain::mcp::server::build_router;
use telebrain::mcp::tools::Tools;

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    let dir = std::env::temp_dir().join(format!("telebrain-mcp-smoke-{}", uuid::Uuid::new_v4()));
    std::fs::create_dir_all(&dir)?;
    let store = Store::connect(dir.join("t.db")).await?;
    let userdata = Arc::new(UserDataStore::new(store.pool().clone()));
    let relay = Arc::new(ReplyRelay::new());
    let tools = Tools::new(
        userdata,
        vec!["claude-code".to_string()],
        "Asia/Taipei".to_string(),
        relay.clone(),
        None,
        0,
        None,
        None,
        dir.clone(),
        None,
    );
    let token = "smoke-token";
    let router = build_router(tools, relay, token);

    let listener = tokio::net::TcpListener::bind(("127.0.0.1", 0)).await?;
    let addr = listener.local_addr()?;
    tokio::spawn(async move {
        axum::serve(listener, router).await.unwrap();
    });
    let base = format!("http://{addr}");
    println!("MCP server 起在 {base}");

    let client = reqwest::Client::new();

    println!("1) 沒帶 token → 期待 401");
    let resp = client
        .post(format!("{base}/mcp"))
        .json(&serde_json::json!({}))
        .send()
        .await?;
    assert_eq!(resp.status(), 401, "沒帶 token 應該被擋");
    println!("   ok: {}", resp.status());

    println!("2) 帶 Origin → 期待 403");
    let resp = client
        .post(format!("{base}/mcp"))
        .header("Origin", "http://evil.example")
        .bearer_auth(token)
        .json(&serde_json::json!({}))
        .send()
        .await?;
    assert_eq!(resp.status(), 403, "帶 Origin 應該被擋");
    println!("   ok: {}", resp.status());

    println!("3) 帶正確 token 初始化 MCP session");
    let init_body = serde_json::json!({
        "jsonrpc": "2.0",
        "id": 1,
        "method": "initialize",
        "params": {
            "protocolVersion": "2025-03-26",
            "capabilities": {},
            "clientInfo": {"name": "mcp_smoke", "version": "0.1"}
        }
    });
    let resp = client
        .post(format!("{base}/mcp"))
        .bearer_auth(token)
        .header("Accept", "application/json, text/event-stream")
        .json(&init_body)
        .send()
        .await?;
    println!("   status={}", resp.status());
    assert!(resp.status().is_success(), "initialize 應該成功");
    let session_id = resp
        .headers()
        .get("mcp-session-id")
        .map(|v| v.to_str().unwrap().to_string())
        .expect("initialize 回應要帶 Mcp-Session-Id");
    println!("   session_id={session_id}");

    println!("4) 呼叫 send_message 工具，確認回覆進了 relay");
    let call_body = serde_json::json!({
        "jsonrpc": "2.0",
        "id": 2,
        "method": "tools/call",
        "params": {
            "name": "send_message",
            "arguments": {"chat_id": "c1", "text": "hi from smoke test"}
        }
    });
    let resp = client
        .post(format!("{base}/mcp"))
        .bearer_auth(token)
        .header("Accept", "application/json, text/event-stream")
        .header("Mcp-Session-Id", &session_id)
        .json(&call_body)
        .send()
        .await?;
    println!("   status={}", resp.status());
    assert!(resp.status().is_success(), "tools/call 應該成功");
    let text = resp.text().await?;
    println!("   body={text}");
    assert!(text.contains("已排入回覆"), "回覆內容應該含工具的回傳文字");

    println!("5) 呼叫 relay endpoint pop 剛剛那筆回覆");
    let resp = client
        .get(format!("{base}/internal/reply-relay?chat_id=c1"))
        .bearer_auth(token)
        .send()
        .await?;
    assert_eq!(resp.status(), 200);
    let payload: serde_json::Value = resp.json().await?;
    println!("   relay payload={payload}");
    assert_eq!(payload["text"], "hi from smoke test");

    println!("全部通過。");
    Ok(())
}
