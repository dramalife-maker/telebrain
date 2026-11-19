//! 待辦外部同步：參數範本、外部編號、MCP 客戶端、同步引擎與設定 API。

pub mod client;
pub mod engine;
#[cfg(test)]
pub mod fake;
pub mod http;
pub mod suggest;
mod template;

pub use template::{
    ExtractError, RESULT_TEXT_LIMIT, StatusMap, TemplateError, TemplateFields, TemplateKind,
    extract_external_id, parse_status_map, render_template, resolve_param_value, scrub_secret,
    split_when, token_hint, truncate_chars, valid_mcp_url, validate_template_value,
    validate_template_with_params,
};
