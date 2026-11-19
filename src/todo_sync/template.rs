use std::collections::HashMap;

use serde_json::{Map, Number, Value};

/// 帶入範本的待辦欄位。空字串表示該欄位沒有值。
#[derive(Debug, Clone)]
pub struct TemplateFields {
    pub title: String,
    pub content: String,
    pub status: String,
    pub type_name: String,
    pub due_at: String,
    pub due_date: String,
    pub due_time: String,
    pub start_at: String,
    pub start_date: String,
    pub start_time: String,
    pub todo_id: Option<i64>,
    pub external_id: String,
    /// 已依待辦值、連接器預設、空白取好的參數值。空字串表示空白。
    pub param_values: HashMap<String, String>,
}

impl TemplateFields {
    /// 沒有指定待辦時的預覽範例。`status` 為 open，其餘文字欄位空白。
    pub fn sample() -> Self {
        Self {
            title: "範例待辦".to_string(),
            content: String::new(),
            status: "open".to_string(),
            type_name: String::new(),
            due_at: String::new(),
            due_date: String::new(),
            due_time: String::new(),
            start_at: String::new(),
            start_date: String::new(),
            start_time: String::new(),
            todo_id: None,
            external_id: String::new(),
            param_values: HashMap::new(),
        }
    }

    /// 試推建立的那一筆。標題固定，其餘文字欄位空白。
    pub fn connection_test() -> Self {
        let mut fields = Self::sample();
        fields.title = "telebrain 連線測試".to_string();
        fields
    }
}

/// `status_map` 的四個狀態。`None` 表示不同步（渲染時拿掉正好是 `{{status}}` 的鍵）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct StatusMap {
    pub open: Option<String>,
    pub doing: Option<String>,
    pub done: Option<String>,
    pub cancelled: Option<String>,
}

impl StatusMap {
    pub fn to_json(&self) -> Value {
        json_status("open", &self.open)
            .as_object()
            .cloned()
            .map(|mut map| {
                insert_status(&mut map, "doing", &self.doing);
                insert_status(&mut map, "done", &self.done);
                insert_status(&mut map, "cancelled", &self.cancelled);
                Value::Object(map)
            })
            .unwrap_or(Value::Null)
    }
}

fn json_status(key: &str, value: &Option<String>) -> Value {
    let mut map = Map::new();
    insert_status(&mut map, key, value);
    Value::Object(map)
}

fn insert_status(map: &mut Map<String, Value>, key: &str, value: &Option<String>) {
    map.insert(
        key.to_string(),
        match value {
            Some(text) => Value::String(text.clone()),
            None => Value::Null,
        },
    );
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TemplateKind {
    Create,
    Update,
}

#[derive(Debug)]
pub struct TemplateError {
    pub message: String,
}

#[derive(Debug)]
pub struct ExtractError {
    pub message: String,
    pub raw: String,
}

const CREATE_PLACEHOLDERS: &[&str] = &[
    "title",
    "content",
    "status",
    "type",
    "due_at",
    "due_date",
    "due_time",
    "start_at",
    "start_date",
    "start_time",
    "todo_id",
];

pub fn parse_status_map(value: &Value) -> Result<StatusMap, String> {
    let obj = value
        .as_object()
        .ok_or_else(|| "狀態對應必須是 JSON 物件".to_string())?;
    for key in ["open", "doing", "done", "cancelled"] {
        if !obj.contains_key(key) {
            return Err(format!("狀態對應缺少 {key}"));
        }
    }
    if obj.len() != 4 {
        return Err("狀態對應只能包含 open、doing、done、cancelled".to_string());
    }
    Ok(StatusMap {
        open: status_entry(obj.get("open").expect("checked"))?,
        doing: status_entry(obj.get("doing").expect("checked"))?,
        done: status_entry(obj.get("done").expect("checked"))?,
        cancelled: status_entry(obj.get("cancelled").expect("checked"))?,
    })
}

fn status_entry(value: &Value) -> Result<Option<String>, String> {
    match value {
        Value::Null => Ok(None),
        Value::String(text) => Ok(Some(text.clone())),
        _ => Err("狀態對應的值必須是字串或 null".to_string()),
    }
}

/// 待辦非空白值優先，其次連接器預設，都沒有則空白。
pub fn resolve_param_value(todo_value: Option<&str>, default_value: Option<&str>) -> String {
    fn present(value: Option<&str>) -> Option<&str> {
        value.map(str::trim).filter(|text| !text.is_empty())
    }
    if let Some(value) = present(todo_value) {
        return value.to_string();
    }
    if let Some(value) = present(default_value) {
        return value.to_string();
    }
    String::new()
}

pub fn validate_template_with_params(
    template: &Value,
    kind: TemplateKind,
    defined: &[&str],
) -> Result<(), TemplateError> {
    validate_template(template, kind, ParamAllow::Defined(defined))
}

pub fn validate_template_value(template: &Value, kind: TemplateKind) -> Result<(), TemplateError> {
    validate_template(template, kind, ParamAllow::Defined(&[]))
}

fn validate_template(
    template: &Value,
    kind: TemplateKind,
    params: ParamAllow<'_>,
) -> Result<(), TemplateError> {
    if !template.is_object() {
        return Err(TemplateError {
            message: "參數範本必須是 JSON 物件".to_string(),
        });
    }
    validate_node(template, kind, params)
}

fn validate_node(
    value: &Value,
    kind: TemplateKind,
    params: ParamAllow<'_>,
) -> Result<(), TemplateError> {
    match value {
        Value::String(text) => {
            for name in placeholders(text) {
                if !allowed(kind, &name, params) {
                    return Err(TemplateError {
                        message: format!("未知的佔位符 {name}"),
                    });
                }
            }
            Ok(())
        }
        Value::Array(items) => {
            for item in items {
                validate_node(item, kind, params)?;
            }
            Ok(())
        }
        Value::Object(map) => {
            for item in map.values() {
                validate_node(item, kind, params)?;
            }
            Ok(())
        }
        _ => Ok(()),
    }
}

pub fn render_template(
    template: &Value,
    fields: &TemplateFields,
    status_map: &StatusMap,
    kind: TemplateKind,
) -> Result<Value, TemplateError> {
    validate_template(template, kind, ParamAllow::Any)?;
    match render_node(template, fields, status_map, kind)? {
        Some(value) => Ok(value),
        None => Ok(Value::Object(Map::new())),
    }
}

fn render_node(
    value: &Value,
    fields: &TemplateFields,
    status_map: &StatusMap,
    kind: TemplateKind,
) -> Result<Option<Value>, TemplateError> {
    match value {
        Value::String(text) => render_string(text, fields, status_map, kind),
        Value::Array(items) => {
            let mut out = Vec::with_capacity(items.len());
            for item in items {
                out.push(render_node(item, fields, status_map, kind)?.unwrap_or(Value::Null));
            }
            Ok(Some(Value::Array(out)))
        }
        Value::Object(map) => {
            let mut out = Map::new();
            for (key, item) in map {
                if let Some(rendered) = render_node(item, fields, status_map, kind)? {
                    out.insert(key.clone(), rendered);
                }
            }
            Ok(Some(Value::Object(out)))
        }
        other => Ok(Some(other.clone())),
    }
}

fn render_string(
    text: &str,
    fields: &TemplateFields,
    status_map: &StatusMap,
    kind: TemplateKind,
) -> Result<Option<Value>, TemplateError> {
    if let Some(name) = exact_placeholder(text) {
        if !allowed(kind, name, ParamAllow::Any) {
            return Err(TemplateError {
                message: format!("未知的佔位符 {name}"),
            });
        }
        return Ok(typed_value(name, fields, status_map));
    }
    Ok(Some(Value::String(replace_embedded(
        text, fields, status_map, kind,
    )?)))
}

fn typed_value(name: &str, fields: &TemplateFields, status_map: &StatusMap) -> Option<Value> {
    match field_value(name, fields, status_map) {
        Field::Remove => None,
        Field::Empty => Some(Value::Null),
        Field::Text(text) => Some(Value::String(text.to_string())),
        Field::Number(number) => Some(Value::Number(Number::from(number))),
    }
}

fn replace_embedded(
    text: &str,
    fields: &TemplateFields,
    status_map: &StatusMap,
    kind: TemplateKind,
) -> Result<String, TemplateError> {
    let mut out = String::new();
    let mut rest = text;
    while let Some(start) = rest.find("{{") {
        out.push_str(&rest[..start]);
        let after = &rest[start + 2..];
        if let Some(end) = after.find("}}") {
            let name = &after[..end];
            if is_placeholder_token(name) {
                if !allowed(kind, name, ParamAllow::Any) {
                    return Err(TemplateError {
                        message: format!("未知的佔位符 {name}"),
                    });
                }
                out.push_str(&embedded_text(name, fields, status_map));
                rest = &after[end + 2..];
                continue;
            }
        }
        out.push_str("{{");
        rest = after;
    }
    out.push_str(rest);
    Ok(out)
}

fn embedded_text(name: &str, fields: &TemplateFields, status_map: &StatusMap) -> String {
    match field_value(name, fields, status_map) {
        Field::Remove | Field::Empty => String::new(),
        Field::Text(text) => text.to_string(),
        Field::Number(number) => number.to_string(),
    }
}

enum Field<'a> {
    Text(&'a str),
    Number(i64),
    Empty,
    Remove,
}

fn field_value<'a>(name: &str, fields: &'a TemplateFields, status_map: &'a StatusMap) -> Field<'a> {
    if let Some(param) = param_name(name) {
        return match fields.param_values.get(param).map(String::as_str) {
            Some(value) if !value.is_empty() => Field::Text(value),
            _ => Field::Empty,
        };
    }
    let text = match name {
        "title" => Some(fields.title.as_str()),
        "content" => Some(fields.content.as_str()),
        "type" => Some(fields.type_name.as_str()),
        "due_at" => Some(fields.due_at.as_str()),
        "due_date" => Some(fields.due_date.as_str()),
        "due_time" => Some(fields.due_time.as_str()),
        "start_at" => Some(fields.start_at.as_str()),
        "start_date" => Some(fields.start_date.as_str()),
        "start_time" => Some(fields.start_time.as_str()),
        "external_id" => Some(fields.external_id.as_str()),
        "todo_id" => {
            return match fields.todo_id {
                Some(id) => Field::Number(id),
                None => Field::Empty,
            };
        }
        "status" => {
            return match status_slot(status_map, &fields.status) {
                None => Field::Remove,
                Some("") => Field::Empty,
                Some(value) => Field::Text(value),
            };
        }
        _ => None,
    };
    match text {
        Some(value) if !value.is_empty() => Field::Text(value),
        _ => Field::Empty,
    }
}

fn status_slot<'a>(map: &'a StatusMap, status: &str) -> Option<&'a str> {
    let slot = match status {
        "open" => &map.open,
        "doing" => &map.doing,
        "done" => &map.done,
        "cancelled" => &map.cancelled,
        _ => return Some(""),
    };
    slot.as_deref()
}

#[derive(Clone, Copy)]
enum ParamAllow<'a> {
    Any,
    Defined(&'a [&'a str]),
}

fn allowed(kind: TemplateKind, name: &str, params: ParamAllow<'_>) -> bool {
    if let Some(param) = param_name(name) {
        return match params {
            ParamAllow::Any => true,
            ParamAllow::Defined(defined) => defined.contains(&param),
        };
    }
    if CREATE_PLACEHOLDERS.contains(&name) {
        return true;
    }
    kind == TemplateKind::Update && name == "external_id"
}

/// `param.<name>` 的名稱。名稱規則與連接器參數相同。
fn param_name(token: &str) -> Option<&str> {
    let name = token.strip_prefix("param.")?;
    let bytes = name.as_bytes();
    if bytes.is_empty() || bytes.len() > 32 || !bytes[0].is_ascii_lowercase() {
        return None;
    }
    bytes[1..]
        .iter()
        .all(|byte| byte.is_ascii_lowercase() || byte.is_ascii_digit() || *byte == b'_')
        .then_some(name)
}

fn is_placeholder_token(name: &str) -> bool {
    is_ident(name) || param_name(name).is_some()
}

fn exact_placeholder(text: &str) -> Option<&str> {
    let name = text.strip_prefix("{{")?.strip_suffix("}}")?;
    is_placeholder_token(name).then_some(name)
}

fn is_ident(name: &str) -> bool {
    let mut chars = name.chars();
    match chars.next() {
        Some(first) if first.is_ascii_alphabetic() || first == '_' => {}
        _ => return false,
    }
    chars.all(|ch| ch.is_ascii_alphanumeric() || ch == '_')
}

fn placeholders(text: &str) -> Vec<String> {
    let mut names = Vec::new();
    let mut rest = text;
    while let Some(start) = rest.find("{{") {
        let after = &rest[start + 2..];
        if let Some(end) = after.find("}}") {
            let name = &after[..end];
            if is_placeholder_token(name) {
                names.push(name.to_string());
            }
            rest = &after[end + 2..];
        } else {
            break;
        }
    }
    names
}

/// 結果文字最多保留的字元數。
pub const RESULT_TEXT_LIMIT: usize = 500;

pub fn truncate_chars(text: &str, limit: usize) -> String {
    text.chars().take(limit).collect()
}

pub fn extract_external_id(
    structured: Option<&Value>,
    text: &str,
    path: &str,
) -> Result<String, ExtractError> {
    let raw = truncate_chars(text, RESULT_TEXT_LIMIT);
    let fail = || ExtractError {
        message: "無法讀取外部編號".to_string(),
        raw: raw.clone(),
    };
    if let Some(value) = structured.filter(|value| value.is_object() || value.is_array()) {
        return id_at(value, path).ok_or_else(fail);
    }
    let parsed = serde_json::from_str::<Value>(text).map_err(|_| fail())?;
    id_at(&parsed, path).ok_or_else(fail)
}

fn id_at(value: &Value, path: &str) -> Option<String> {
    if path.is_empty() {
        return None;
    }
    let mut current = value;
    for part in path.split('.') {
        if part.is_empty() {
            return None;
        }
        current = match current {
            Value::Object(map) => map.get(part)?,
            Value::Array(items) => items.get(part.parse::<usize>().ok()?)?,
            _ => return None,
        };
    }
    match current {
        Value::String(text) if !text.is_empty() => Some(text.clone()),
        Value::Number(number) => Some(number.to_string()),
        _ => None,
    }
}

/// 將 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:MM` 拆成日期與時間。沒有時間時時間是空字串。
pub fn split_when(value: Option<&str>) -> (String, String) {
    let Some(value) = value.map(str::trim).filter(|text| !text.is_empty()) else {
        return (String::new(), String::new());
    };
    match value.split_once(' ') {
        Some((date, time)) => (date.to_string(), time.to_string()),
        None => (value.to_string(), String::new()),
    }
}

pub fn scrub_secret(message: &str, token: &str) -> String {
    if token.is_empty() {
        return message.to_string();
    }
    message.replace(token, "••••")
}

pub fn token_hint(token: &str) -> String {
    let count = token.chars().count();
    if count == 0 {
        return String::new();
    }
    token.chars().skip(count.saturating_sub(4)).collect()
}

pub fn valid_mcp_url(url: &str) -> bool {
    let url = url.trim();
    let Some(rest) = url
        .strip_prefix("https://")
        .or_else(|| url.strip_prefix("http://"))
    else {
        return false;
    };
    !rest.is_empty()
        && !rest.starts_with('/')
        && !url.chars().any(char::is_whitespace)
        && !rest.starts_with('.')
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn fields(title: &str, status: &str) -> TemplateFields {
        TemplateFields {
            title: title.to_string(),
            content: String::new(),
            status: status.to_string(),
            type_name: String::new(),
            due_at: String::new(),
            due_date: String::new(),
            due_time: String::new(),
            start_at: String::new(),
            start_date: String::new(),
            start_time: String::new(),
            todo_id: None,
            external_id: "ext-1".to_string(),
            param_values: HashMap::new(),
        }
    }

    fn map() -> StatusMap {
        StatusMap {
            open: Some("未開始".to_string()),
            doing: Some("進行中".to_string()),
            done: Some("已完成".to_string()),
            cancelled: None,
        }
    }

    #[test]
    fn 未知佔位符被拒絕並點名() {
        let err = validate_template_value(&json!({"name": "{{titel}}"}), TemplateKind::Create)
            .expect_err("未知佔位符應被拒絕");
        assert!(err.message.contains("titel"), "{}", err.message);
    }

    #[test]
    fn 整串佔位符代入型別值_嵌入代入文字_空日期為_null() {
        let rendered = render_template(
            &json!({"name": "{{title}}", "note": "待辦：{{title}}", "due": "{{due_date}}", "difficulty": "中"}),
            &fields("報價單", "open"),
            &map(),
            TemplateKind::Create,
        )
        .unwrap();
        assert_eq!(
            rendered,
            json!({"name": "報價單", "note": "待辦：報價單", "due": null, "difficulty": "中"})
        );
    }

    #[test]
    fn 狀態對應_null_時移除該鍵() {
        let rendered = render_template(
            &json!({"task_id": "{{external_id}}", "status": "{{status}}"}),
            &fields("報價單", "cancelled"),
            &map(),
            TemplateKind::Update,
        )
        .unwrap();
        assert_eq!(rendered, json!({"task_id": "ext-1"}));
        assert!(rendered.get("status").is_none());
    }

    #[test]
    fn 非_json_文字無法讀取外部編號() {
        let err = extract_external_id(None, "已建立任務", "id").expect_err("應失敗");
        assert!(err.message.contains("無法讀取外部編號"), "{}", err.message);
        assert_eq!(err.raw, "已建立任務");
    }

    #[test]
    fn 路徑可讀物件鍵與陣列索引() {
        let data = json!({"data": {"id": 15}, "results": [{"id": "abc"}]});
        assert_eq!(
            extract_external_id(Some(&data), "", "data.id").unwrap(),
            "15"
        );
        assert_eq!(
            extract_external_id(Some(&data), "", "results.0.id").unwrap(),
            "abc"
        );
    }

    #[test]
    fn param_value_prefers_todo_then_default_then_blank() {
        assert_eq!(resolve_param_value(Some("TOP"), Some("MIR")), "TOP");
        assert_eq!(resolve_param_value(None, Some("MIR")), "MIR");
        assert_eq!(resolve_param_value(Some(""), Some("MIR")), "MIR");
        assert_eq!(resolve_param_value(None, None), "");
    }

    #[test]
    fn param_placeholder_renders_todo_value_and_default() {
        let mut todo = fields("報價單", "open");
        todo.param_values
            .insert("project".to_string(), "TOP".to_string());
        let overridden = render_template(
            &json!({"project": "{{param.project}}"}),
            &todo,
            &map(),
            TemplateKind::Create,
        )
        .unwrap();
        assert_eq!(overridden, json!({"project": "TOP"}));

        let mut fallback = fields("報價單", "open");
        fallback
            .param_values
            .insert("project".to_string(), "MIR".to_string());
        let rendered = render_template(
            &json!({
                "project": "{{param.project}}",
                "note": "專案 {{param.project}}"
            }),
            &fallback,
            &map(),
            TemplateKind::Create,
        )
        .unwrap();
        assert_eq!(rendered, json!({"project": "MIR", "note": "專案 MIR"}));
    }

    #[test]
    fn param_placeholder_blank_is_null_when_exact_and_empty_when_embedded() {
        let mut fields = fields("報價單", "open");
        fields
            .param_values
            .insert("project".to_string(), String::new());
        let rendered = render_template(
            &json!({
                "project": "{{param.project}}",
                "note": "專案 {{param.project}}"
            }),
            &fields,
            &map(),
            TemplateKind::Create,
        )
        .unwrap();
        assert_eq!(rendered, json!({"project": null, "note": "專案 "}));
    }

    #[test]
    fn undefined_param_placeholder_is_rejected() {
        let err = validate_template_with_params(
            &json!({"owner": "{{param.owner}}"}),
            TemplateKind::Create,
            &[],
        )
        .expect_err("未定義的參數佔位符應被拒絕");
        assert!(err.message.contains("param.owner"), "{}", err.message);
    }

    #[test]
    fn 新增範本不得使用_external_id() {
        let err =
            validate_template_value(&json!({"task_id": "{{external_id}}"}), TemplateKind::Create)
                .expect_err("create 不允許 external_id");
        assert!(err.message.contains("external_id"), "{}", err.message);
    }
}
