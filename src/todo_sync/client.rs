//! 以 streamable HTTP 呼叫運營者設定的外部 MCP。錯誤文字不得留下 token。

use std::time::Duration;

use rmcp::ServiceExt;
use rmcp::model::{CallToolRequestParams, ClientInfo, PaginatedRequestParams};
use rmcp::transport::StreamableHttpClientTransport;
use rmcp::transport::streamable_http_client::StreamableHttpClientTransportConfig;
use serde_json::Value;

use super::template::{RESULT_TEXT_LIMIT, scrub_secret, truncate_chars};

const CALL_TIMEOUT: Duration = Duration::from_secs(30);

pub struct RemoteTool {
    pub name: String,
    pub description: Option<String>,
    pub input_schema: Value,
}

pub struct ToolCallOutput {
    pub text: String,
    pub structured: Option<Value>,
    pub is_error: bool,
}

pub async fn list_remote_tools(url: &str, token: &str) -> Result<Vec<RemoteTool>, String> {
    let url = url.to_string();
    let token = token.to_string();
    match tokio::time::timeout(CALL_TIMEOUT, list_tools_inner(&url, &token)).await {
        Ok(result) => result,
        Err(_) => Err(scrub_secret("外部 MCP 逾時", &token)),
    }
}

pub async fn call_remote_tool(
    url: &str,
    token: &str,
    name: &str,
    args: &Value,
) -> Result<ToolCallOutput, String> {
    let url = url.to_string();
    let token = token.to_string();
    let name = name.to_string();
    let args = args.clone();
    match tokio::time::timeout(CALL_TIMEOUT, call_tool_inner(&url, &token, &name, &args)).await {
        Ok(result) => result,
        Err(_) => Err(scrub_secret("外部 MCP 逾時", &token)),
    }
}

async fn list_tools_inner(url: &str, token: &str) -> Result<Vec<RemoteTool>, String> {
    let mut config = StreamableHttpClientTransportConfig::with_uri(url);
    if !token.is_empty() {
        config = config.auth_header(token);
    }
    let client = ClientInfo::default()
        .serve(StreamableHttpClientTransport::from_config(config))
        .await
        .map_err(|err| scrub_secret(&err.to_string(), token))?;
    let mut cursor = None;
    let mut tools = Vec::new();
    let listed = async {
        loop {
            let params = cursor
                .clone()
                .map(|cursor| PaginatedRequestParams::default().with_cursor(Some(cursor)));
            let page = client
                .list_tools(params)
                .await
                .map_err(|err| err.to_string())?;
            for tool in page.tools {
                let schema = Value::Object((*tool.input_schema).clone());
                tools.push(RemoteTool {
                    name: tool.name.into_owned(),
                    description: tool.description.map(|text| text.into_owned()),
                    input_schema: schema,
                });
            }
            cursor = page.next_cursor.filter(|next| !next.is_empty());
            if cursor.is_none() {
                break;
            }
        }
        Ok(tools)
    }
    .await;
    let _ = client.cancel().await;
    listed.map_err(|err: String| scrub_secret(&err, token))
}

async fn call_tool_inner(
    url: &str,
    token: &str,
    name: &str,
    args: &Value,
) -> Result<ToolCallOutput, String> {
    let arguments = args
        .as_object()
        .cloned()
        .ok_or_else(|| "參數必須是 JSON 物件".to_string())?;
    let mut config = StreamableHttpClientTransportConfig::with_uri(url);
    if !token.is_empty() {
        config = config.auth_header(token);
    }
    let client = ClientInfo::default()
        .serve(StreamableHttpClientTransport::from_config(config))
        .await
        .map_err(|err| scrub_secret(&err.to_string(), token))?;
    let called = client
        .call_tool(CallToolRequestParams::new(name.to_string()).with_arguments(arguments))
        .await;
    let _ = client.cancel().await;
    let result = called.map_err(|err| scrub_secret(&err.to_string(), token))?;
    let mut text = String::new();
    for block in &result.content {
        if let Some(part) = block.as_text() {
            text.push_str(&part.text);
        }
    }
    Ok(ToolCallOutput {
        text: truncate_chars(&text, RESULT_TEXT_LIMIT),
        structured: result.structured_content,
        is_error: result.is_error == Some(true),
    })
}
