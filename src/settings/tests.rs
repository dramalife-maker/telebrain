use std::path::PathBuf;
use std::sync::Arc;

use axum::body::Body;
use axum::http::{Request, StatusCode};
use tower::ServiceExt;

use super::handlers::unimplemented_apply;
use super::state::SettingsState;
use super::*;
use crate::config::SECRET_MASK;

const MINIMAL_VALID: &str = r#"
database: db.sqlite3
chat:
  token: "bot-token"
  admin_id: 1
  group_id: -100
  allowed:
    -100:
      user_ids: [1]
mcp:
  token: "mcp-token"
brain:
  agent: claude-code
agents:
  claude-code:
    command: claude
"#;

fn temp_config(contents: &str) -> PathBuf {
    let nanos = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap()
        .as_nanos();
    let dir = std::env::temp_dir().join(format!(
        "telebrain-settings-test-{nanos}-{:?}",
        std::thread::current().id()
    ));
    std::fs::create_dir_all(&dir).unwrap();
    let path = dir.join("config.yaml");
    std::fs::write(&path, contents).unwrap();
    path
}

fn test_state(config_path: PathBuf) -> SettingsState {
    SettingsState {
        config_path: Arc::new(config_path),
        bound_by_us: None,
        apply: unimplemented_apply(),
    }
}

async fn call(router: Router, req: Request<Body>) -> (StatusCode, String) {
    let response = router.oneshot(req).await.unwrap();
    let status = response.status();
    let bytes = axum::body::to_bytes(response.into_body(), usize::MAX)
        .await
        .unwrap();
    (status, String::from_utf8(bytes.to_vec()).unwrap())
}

fn get(uri: &str) -> Request<Body> {
    Request::builder().uri(uri).body(Body::empty()).unwrap()
}

fn json_req(method: &str, uri: &str, body: serde_json::Value) -> Request<Body> {
    Request::builder()
        .method(method)
        .uri(uri)
        .header("content-type", "application/json")
        .body(Body::from(serde_json::to_string(&body).unwrap()))
        .unwrap()
}

#[tokio::test]
async fn get_settings_回傳內嵌html() {
    let router = router(test_state(temp_config(MINIMAL_VALID)));
    let (status, body) = call(router, get("/settings")).await;
    assert_eq!(status, StatusCode::OK);
    assert!(
        body.contains("<html"),
        "應為 HTML 頁面，實際開頭：{:.80}",
        body
    );
}

#[tokio::test]
async fn get_config_遮罩token不回傳明文() {
    let router = router(test_state(temp_config(MINIMAL_VALID)));
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["config"]["chat"]["token"], SECRET_MASK);
    assert!(!body.contains("bot-token"), "回應不得含明文 token：{body}");
}

#[tokio::test]
async fn get_config_設定檔損壞時回傳錯誤摘要() {
    let router = router(test_state(temp_config("chat: [不是合法結構")));
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("格式錯誤"),
        "實際：{body}"
    );
}

/// 指定一個當下空閒的 mcp port，避免與本機正在跑的服務撞 port。
fn minimal_with_free_port() -> String {
    let free = std::net::TcpListener::bind(("127.0.0.1", 0))
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    MINIMAL_VALID.replace("mcp:\n  token:", &format!("mcp:\n  port: {free}\n  token:"))
}

#[tokio::test]
async fn put_config_遮罩token保留原值並寫檔() {
    let path = temp_config(&minimal_with_free_port());
    let router = router(test_state(path.clone()));

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut config = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    config["brain"]["model"] = serde_json::json!("haiku");

    let (status, body) = call(router, json_req("PUT", "/settings/api/config", config)).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let reloaded = crate::config::Config::load(&path).unwrap();
    assert_eq!(
        reloaded.chat.token, "bot-token",
        "遮罩未動的 token 應保留原值"
    );
    assert_eq!(reloaded.brain.model.as_deref(), Some("haiku"));
    assert!(
        crate::config::backup_path(&path).exists(),
        "寫入前應產生 .bak 備份"
    );
}

#[tokio::test]
async fn put_config_port被佔用時回400逐欄位錯誤且不寫檔() {
    let path = temp_config(MINIMAL_VALID);
    let original_text = std::fs::read_to_string(&path).unwrap();
    let router = router(test_state(path.clone()));

    let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
    let occupied = held.local_addr().unwrap().port();

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut config = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    config["mcp"]["port"] = serde_json::json!(occupied);

    let (status, body) = call(router, json_req("PUT", "/settings/api/config", config)).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let fields: Vec<&str> = json["errors"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|e| e["field"].as_str())
        .collect();
    assert!(fields.contains(&"mcp.port"), "實際：{fields:?}");
    assert_eq!(
        std::fs::read_to_string(&path).unwrap(),
        original_text,
        "驗證失敗不得動原檔"
    );
}

#[tokio::test]
async fn check_port_已佔用與空閒() {
    let router = router(test_state(temp_config(MINIMAL_VALID)));

    let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
    let occupied = held.local_addr().unwrap().port();
    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/check-port",
            serde_json::json!({"host": "127.0.0.1", "port": occupied}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["available"],
        false
    );

    let free = std::net::TcpListener::bind(("127.0.0.1", 0))
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    let (_, body) = call(
        router,
        json_req(
            "POST",
            "/settings/api/check-port",
            serde_json::json!({"host": "127.0.0.1", "port": free}),
        ),
    )
    .await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["available"],
        true
    );
}

#[tokio::test]
async fn apply_回呼成功與失敗都反映於回應() {
    let path = temp_config(MINIMAL_VALID);
    let ok_state = SettingsState {
        config_path: Arc::new(path.clone()),
        bound_by_us: None,
        apply: Arc::new(|| Box::pin(async { Ok(()) })),
    };
    let (_, body) = call(
        router(ok_state),
        json_req("POST", "/settings/api/apply", serde_json::json!({})),
    )
    .await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["ok"],
        true
    );

    let fail_state = SettingsState {
        config_path: Arc::new(path),
        bound_by_us: None,
        apply: Arc::new(|| Box::pin(async { Err("重建失敗：port 被佔用".to_string()) })),
    };
    let (_, body) = call(
        router(fail_state),
        json_req("POST", "/settings/api/apply", serde_json::json!({})),
    )
    .await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("重建失敗"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn 跨源請求被擋_同源與無origin放行() {
    let router = router(test_state(temp_config(MINIMAL_VALID)));

    let cross = Request::builder()
        .method("POST")
        .uri("/settings/api/apply")
        .header("content-type", "application/json")
        .header("host", "127.0.0.1:8765")
        .header("origin", "http://evil.example")
        .body(Body::from("{}"))
        .unwrap();
    let (status, _) = call(router.clone(), cross).await;
    assert_eq!(status, StatusCode::FORBIDDEN);

    let same = Request::builder()
        .method("POST")
        .uri("/settings/api/apply")
        .header("content-type", "application/json")
        .header("host", "127.0.0.1:8765")
        .header("origin", "http://127.0.0.1:8765")
        .body(Body::from("{}"))
        .unwrap();
    let (status, _) = call(router, same).await;
    assert_eq!(status, StatusCode::OK);
}
