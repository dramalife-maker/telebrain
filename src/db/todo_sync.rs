//! 連接器與同步設定的資料庫存取。token 只留在資料列，不寫進 log。

use std::collections::HashSet;

use serde_json::Value;
use sqlx::Row;

use super::userdata::UserDataStore;
use crate::todo_sync::{
    StatusMap, TemplateError, TemplateKind, parse_status_map, valid_mcp_url,
    validate_template_with_params,
};

#[derive(Debug, Clone)]
pub struct ConnectorRecord {
    pub id: i64,
    pub name: String,
    pub enabled: bool,
    pub url: String,
    pub token: String,
    pub create_tool: String,
    pub create_args: Value,
    pub id_path: String,
    pub update_tool: Option<String>,
    pub update_args: Option<Value>,
    pub status_map: StatusMap,
    pub params: Vec<ConnectorParam>,
}

/// 連接器定義的額外參數。`name` 是範本 `{{param.<name>}}` 的名稱。
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
pub struct ConnectorParam {
    pub name: String,
    pub label: String,
    pub description: String,
    pub required: bool,
    pub default: Option<String>,
}

#[derive(Debug, Clone)]
pub struct ConnectorWrite {
    pub name: String,
    pub enabled: bool,
    pub url: String,
    pub token: String,
    pub create_tool: String,
    pub create_args: Value,
    pub id_path: String,
    pub update_tool: Option<String>,
    pub update_args: Option<Value>,
    pub status_map: StatusMap,
    pub params: Vec<ConnectorParam>,
}

#[derive(Debug)]
pub enum ConnectorError {
    Invalid(String),
    NotFound,
    Db(sqlx::Error),
}

impl From<sqlx::Error> for ConnectorError {
    fn from(err: sqlx::Error) -> Self {
        Self::Db(err)
    }
}

impl From<TemplateError> for ConnectorError {
    fn from(err: TemplateError) -> Self {
        Self::Invalid(err.message)
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SyncSettings {
    pub interval_hours: i64,
    pub default_connector_id: Option<i64>,
}

pub struct ConnectorInput<'a> {
    pub name: &'a str,
    pub enabled: bool,
    pub url: &'a str,
    pub token: &'a str,
    pub create_tool: &'a str,
    pub create_args: &'a Value,
    pub id_path: &'a str,
    pub update_tool: Option<&'a str>,
    pub update_args: Option<&'a Value>,
    pub status_map: &'a Value,
    pub params: &'a Value,
}

pub fn normalize_connector(input: ConnectorInput<'_>) -> Result<ConnectorWrite, ConnectorError> {
    let name = input.name.trim();
    let len = name.chars().count();
    if !(1..=40).contains(&len) {
        return Err(ConnectorError::Invalid("名稱需為 1 到 40 個字".to_string()));
    }
    let url = input.url.trim();
    if !valid_mcp_url(url) {
        return Err(ConnectorError::Invalid(
            "MCP 網址必須是 http 或 https".to_string(),
        ));
    }
    let create_tool = input.create_tool.trim();
    if create_tool.is_empty() {
        return Err(ConnectorError::Invalid("新增工具不可為空".to_string()));
    }
    let params = normalize_params(input.params).map_err(ConnectorError::Invalid)?;
    let defined: Vec<&str> = params.iter().map(|param| param.name.as_str()).collect();
    validate_template_with_params(input.create_args, TemplateKind::Create, &defined)?;
    let update_tool = input
        .update_tool
        .map(str::trim)
        .filter(|tool| !tool.is_empty())
        .map(str::to_string);
    let update_args = match (&update_tool, input.update_args) {
        (Some(_), Some(args)) => {
            validate_template_with_params(args, TemplateKind::Update, &defined)?;
            Some(args.clone())
        }
        (Some(_), None) => {
            return Err(ConnectorError::Invalid(
                "有更新工具時必須提供更新參數範本".to_string(),
            ));
        }
        (None, Some(_)) => {
            return Err(ConnectorError::Invalid(
                "未設定更新工具時不能有更新參數範本".to_string(),
            ));
        }
        (None, None) => None,
    };
    let status_map = parse_status_map(input.status_map).map_err(ConnectorError::Invalid)?;
    Ok(ConnectorWrite {
        name: name.to_string(),
        enabled: input.enabled,
        url: url.to_string(),
        token: input.token.to_string(),
        create_tool: create_tool.to_string(),
        create_args: input.create_args.clone(),
        id_path: input.id_path.trim().to_string(),
        update_tool,
        update_args,
        status_map,
        params,
    })
}

/// 參數名稱：小寫開頭，之後只允許小寫、數字、底線，最多 32 個字元。
pub fn valid_param_name(name: &str) -> bool {
    let bytes = name.as_bytes();
    if bytes.is_empty() || bytes.len() > 32 {
        return false;
    }
    if !bytes[0].is_ascii_lowercase() {
        return false;
    }
    bytes[1..]
        .iter()
        .all(|byte| byte.is_ascii_lowercase() || byte.is_ascii_digit() || *byte == b'_')
}

pub fn normalize_params(value: &Value) -> Result<Vec<ConnectorParam>, String> {
    let items = value
        .as_array()
        .ok_or_else(|| "參數定義必須是陣列".to_string())?;
    if items.len() > 10 {
        return Err("參數最多 10 個".to_string());
    }
    let mut seen = HashSet::new();
    let mut out = Vec::with_capacity(items.len());
    for item in items {
        let obj = item
            .as_object()
            .ok_or_else(|| "參數定義必須是物件".to_string())?;
        let name = obj
            .get("name")
            .and_then(Value::as_str)
            .ok_or_else(|| "參數名稱不正確".to_string())?;
        if !valid_param_name(name) {
            return Err("參數名稱格式不正確".to_string());
        }
        if !seen.insert(name.to_string()) {
            return Err("參數名稱重複".to_string());
        }
        let label = obj
            .get("label")
            .and_then(Value::as_str)
            .ok_or_else(|| "參數顯示名稱不正確".to_string())?;
        let label = label.trim();
        if !(1..=40).contains(&label.chars().count()) {
            return Err("參數顯示名稱需為 1 到 40 個字".to_string());
        }
        let description = obj
            .get("description")
            .and_then(Value::as_str)
            .ok_or_else(|| "參數說明不正確".to_string())?;
        if description.chars().count() > 200 {
            return Err("參數說明最多 200 個字".to_string());
        }
        let required = obj
            .get("required")
            .and_then(Value::as_bool)
            .ok_or_else(|| "參數是否必填必須是布林值".to_string())?;
        let default = match obj.get("default") {
            None | Some(Value::Null) => None,
            Some(Value::String(text)) => {
                if text.chars().count() > 500 {
                    return Err("參數預設值最多 500 個字".to_string());
                }
                let trimmed = text.trim();
                if trimmed.is_empty() {
                    None
                } else {
                    Some(trimmed.to_string())
                }
            }
            Some(_) => return Err("參數預設值必須是字串或 null".to_string()),
        };
        out.push(ConnectorParam {
            name: name.to_string(),
            label: label.to_string(),
            description: description.to_string(),
            required,
            default,
        });
    }
    Ok(out)
}

fn json_text(value: &Value) -> String {
    serde_json::to_string(value).unwrap_or_else(|_| "null".to_string())
}

fn map_write_error(err: sqlx::Error) -> ConnectorError {
    if err
        .as_database_error()
        .is_some_and(|db| db.is_unique_violation())
    {
        ConnectorError::Invalid("已有同名的連接器".to_string())
    } else {
        ConnectorError::Db(err)
    }
}

fn record_from_row(row: sqlx::sqlite::SqliteRow) -> Result<ConnectorRecord, ConnectorError> {
    let create_args: String = row.get("create_args");
    let update_args: Option<String> = row.get("update_args");
    let status_map: String = row.get("status_map");
    let enabled: i64 = row.get("enabled");
    let create_args = serde_json::from_str(&create_args)
        .map_err(|err| ConnectorError::Invalid(format!("新增參數範本無法解析：{err}")))?;
    let update_args = update_args
        .map(|text| serde_json::from_str(&text))
        .transpose()
        .map_err(|err| ConnectorError::Invalid(format!("更新參數範本無法解析：{err}")))?;
    let status_value: Value = serde_json::from_str(&status_map)
        .map_err(|err| ConnectorError::Invalid(format!("狀態對應無法解析：{err}")))?;
    let params_text: String = row.get("params");
    let params: Vec<ConnectorParam> = serde_json::from_str(&params_text)
        .map_err(|err| ConnectorError::Invalid(format!("參數定義無法解析：{err}")))?;
    Ok(ConnectorRecord {
        id: row.get("id"),
        name: row.get("name"),
        enabled: enabled != 0,
        url: row.get("url"),
        token: row.get("token"),
        create_tool: row.get("create_tool"),
        create_args,
        id_path: row.get("id_path"),
        update_tool: row.get("update_tool"),
        update_args,
        status_map: parse_status_map(&status_value).map_err(ConnectorError::Invalid)?,
        params,
    })
}

fn params_json(params: &[ConnectorParam]) -> String {
    json_text(&serde_json::to_value(params).unwrap_or(Value::Array(Vec::new())))
}

impl UserDataStore {
    pub async fn list_connectors(&self) -> Result<Vec<ConnectorRecord>, ConnectorError> {
        let rows = sqlx::query(
            "SELECT id, name, enabled, url, token, create_tool, create_args, \
             id_path, update_tool, update_args, status_map, params \
             FROM todo_connectors ORDER BY id",
        )
        .fetch_all(self.pool())
        .await?;
        rows.into_iter().map(record_from_row).collect()
    }

    pub async fn get_connector(&self, id: i64) -> Result<Option<ConnectorRecord>, ConnectorError> {
        let row = sqlx::query(
            "SELECT id, name, enabled, url, token, create_tool, create_args, \
             id_path, update_tool, update_args, status_map, params \
             FROM todo_connectors WHERE id = ?",
        )
        .bind(id)
        .fetch_optional(self.pool())
        .await?;
        row.map(record_from_row).transpose()
    }

    pub async fn insert_connector(&self, write: &ConnectorWrite) -> Result<i64, ConnectorError> {
        let id = sqlx::query_scalar(
            "INSERT INTO todo_connectors \
             (name, enabled, url, token, create_tool, create_args, id_path, update_tool, update_args, status_map, params) \
             VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
        )
        .bind(&write.name)
        .bind(i64::from(write.enabled))
        .bind(&write.url)
        .bind(&write.token)
        .bind(&write.create_tool)
        .bind(json_text(&write.create_args))
        .bind(&write.id_path)
        .bind(&write.update_tool)
        .bind(write.update_args.as_ref().map(json_text))
        .bind(json_text(&write.status_map.to_json()))
        .bind(params_json(&write.params))
        .fetch_one(self.pool())
        .await
        .map_err(map_write_error)?;
        Ok(id)
    }

    pub async fn replace_connector(
        &self,
        id: i64,
        write: &ConnectorWrite,
    ) -> Result<(), ConnectorError> {
        let result = sqlx::query(
            "UPDATE todo_connectors SET name = ?, enabled = ?, url = ?, token = ?, \
             create_tool = ?, create_args = ?, id_path = ?, update_tool = ?, update_args = ?, \
             status_map = ?, params = ? WHERE id = ?",
        )
        .bind(&write.name)
        .bind(i64::from(write.enabled))
        .bind(&write.url)
        .bind(&write.token)
        .bind(&write.create_tool)
        .bind(json_text(&write.create_args))
        .bind(&write.id_path)
        .bind(&write.update_tool)
        .bind(write.update_args.as_ref().map(json_text))
        .bind(json_text(&write.status_map.to_json()))
        .bind(params_json(&write.params))
        .bind(id)
        .execute(self.pool())
        .await
        .map_err(map_write_error)?;
        if result.rows_affected() == 0 {
            return Err(ConnectorError::NotFound);
        }
        Ok(())
    }

    pub async fn delete_connector(&self, id: i64) -> Result<(), ConnectorError> {
        let mut tx = self.pool().begin().await?;
        let exists: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todo_connectors WHERE id = ?")
            .bind(id)
            .fetch_optional(&mut *tx)
            .await?;
        if exists.is_none() {
            return Err(ConnectorError::NotFound);
        }
        sqlx::query("UPDATE todo_types SET connector_id = NULL WHERE connector_id = ?")
            .bind(id)
            .execute(&mut *tx)
            .await?;
        sqlx::query(
            "UPDATE todo_sync_settings SET default_connector_id = NULL WHERE default_connector_id = ?",
        )
        .bind(id)
        .execute(&mut *tx)
        .await?;
        sqlx::query("DELETE FROM todo_connectors WHERE id = ?")
            .bind(id)
            .execute(&mut *tx)
            .await?;
        tx.commit().await?;
        Ok(())
    }

    pub async fn connector_exists(&self, id: i64) -> Result<bool, sqlx::Error> {
        let exists: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todo_connectors WHERE id = ?")
            .bind(id)
            .fetch_optional(self.pool())
            .await?;
        Ok(exists.is_some())
    }

    pub async fn sync_settings(&self) -> Result<SyncSettings, sqlx::Error> {
        let row = sqlx::query(
            "SELECT interval_hours, default_connector_id FROM todo_sync_settings WHERE id = 1",
        )
        .fetch_optional(self.pool())
        .await?;
        Ok(match row {
            Some(row) => SyncSettings {
                interval_hours: row.get("interval_hours"),
                default_connector_id: row.get("default_connector_id"),
            },
            None => SyncSettings {
                interval_hours: 3,
                default_connector_id: None,
            },
        })
    }

    pub async fn save_sync_settings(&self, settings: &SyncSettings) -> Result<(), ConnectorError> {
        if !(1..=24).contains(&settings.interval_hours) {
            return Err(ConnectorError::Invalid(
                "間隔必須是 1 到 24 小時".to_string(),
            ));
        }
        if let Some(id) = settings.default_connector_id
            && !self.connector_exists(id).await?
        {
            return Err(ConnectorError::Invalid("找不到該連接器".to_string()));
        }
        sqlx::query(
            "INSERT INTO todo_sync_settings (id, interval_hours, default_connector_id) \
             VALUES (1, ?, ?) \
             ON CONFLICT(id) DO UPDATE SET \
             interval_hours = excluded.interval_hours, \
             default_connector_id = excluded.default_connector_id",
        )
        .bind(settings.interval_hours)
        .bind(settings.default_connector_id)
        .execute(self.pool())
        .await?;
        Ok(())
    }
}
