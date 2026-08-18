//! 專案註冊。人手操作：Telegram `/project` 或桌面專案工具。
//! MCP 沒有對應的寫入工具（只能 list／propose）。
//!
//! 對應 Python 版 `projects.py`。`next_proposal`/`decide_proposal`
//! （`project_proposals` 表）留到 M6 MCP server 實作 `project_propose`
//! 工具時再一起加，這裡先做 `/project` 指令實際會用到的部分。

use sqlx::Row;
use sqlx::sqlite::SqlitePool;

#[derive(Debug, thiserror::Error)]
#[error("{0}")]
pub struct ProjectError(pub String);

impl ProjectError {
    pub fn is_not_found(&self) -> bool {
        self.0.contains("找不到專案")
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ProjectRow {
    pub id: i64,
    pub name: String,
    pub path: String,
    pub aliases: Vec<String>,
    pub writable: bool,
    pub enabled: bool,
    pub description: String,
    pub system_prompt: Option<String>,
}

#[derive(Debug, Clone)]
pub struct ProjectWrite {
    pub name: String,
    pub path: String,
    pub writable: bool,
    pub enabled: bool,
    pub description: String,
    pub aliases: Vec<String>,
    pub system_prompt: Option<String>,
}

fn not_found(name: &str) -> ProjectError {
    ProjectError(format!("找不到專案 {name:?}。"))
}

fn not_found_id(id: i64) -> ProjectError {
    ProjectError(format!("找不到專案 #{id}。"))
}

fn parse_aliases(raw: &str) -> Vec<String> {
    serde_json::from_str(raw).unwrap_or_default()
}

fn encode_aliases(aliases: &[String]) -> String {
    serde_json::to_string(aliases).unwrap_or_else(|_| "[]".to_string())
}

fn project_row_from(row: sqlx::sqlite::SqliteRow) -> ProjectRow {
    let aliases_raw: String = row.get("aliases");
    let writable: i64 = row.get("writable");
    let enabled: i64 = row.get("enabled");
    ProjectRow {
        id: row.get("id"),
        name: row.get("name"),
        path: row.get("path"),
        aliases: parse_aliases(&aliases_raw),
        writable: writable != 0,
        enabled: enabled != 0,
        description: row.get("description"),
        system_prompt: row.get("system_prompt"),
    }
}

/// 檢查並轉成絕對路徑；目錄必須存在。
pub fn resolve_path(path: &str) -> Result<String, ProjectError> {
    let expanded = expand_tilde(path);
    let target = std::path::Path::new(&expanded);
    if !target.is_dir() {
        return Err(ProjectError(format!(
            "{} 不是一個存在的目錄。",
            target.display()
        )));
    }
    let resolved = target
        .canonicalize()
        .map_err(|e| ProjectError(format!("無法解析路徑 {}：{e}", target.display())))?;
    // canonicalize 在 Windows 上會回傳 \\?\ 前綴的擴充路徑；去掉它比較好讀。
    let display = resolved.to_string_lossy().to_string();
    Ok(display
        .strip_prefix(r"\\?\")
        .unwrap_or(&display)
        .to_string())
}

fn expand_tilde(path: &str) -> String {
    if let Some(rest) = path.strip_prefix('~') {
        if rest.is_empty() || rest.starts_with('/') || rest.starts_with('\\') {
            if let Ok(home) = std::env::var("HOME").or_else(|_| std::env::var("USERPROFILE")) {
                return format!("{home}{rest}");
            }
        }
    }
    path.to_string()
}

/// canonicalize 後去掉 Windows `\\?\` 前綴。
pub fn strip_extended_path_prefix(path: &str) -> &str {
    path.strip_prefix(r"\\?\").unwrap_or(path)
}

fn is_under_project_root(file_path: &str, project_root: &str) -> bool {
    let file = strip_extended_path_prefix(file_path);
    let root = strip_extended_path_prefix(project_root);
    if file == root {
        return false;
    }
    if !file.starts_with(root) {
        return false;
    }
    let rest = &file[root.len()..];
    rest.starts_with('/') || rest.starts_with('\\')
}

/// `send_file` 路徑驗證：必須是 enabled 專案內的普通檔，且 ≤ 50 MiB。
pub async fn validate_send_file_path(
    pool: &SqlitePool,
    path: &str,
) -> Result<String, ProjectError> {
    let expanded = expand_tilde(path.trim());
    if expanded.is_empty() {
        return Err(ProjectError("path 不能是空的。".to_string()));
    }
    let target = std::path::Path::new(&expanded);
    let resolved = target.canonicalize().map_err(|_| {
        ProjectError("無法解析路徑；請傳絕對路徑。".to_string())
    })?;
    if resolved.is_dir() {
        return Err(ProjectError("路徑是目錄，不是檔案。".to_string()));
    }
    if !resolved.is_file() {
        return Err(ProjectError("檔案不存在。".to_string()));
    }
    let display = strip_extended_path_prefix(&resolved.to_string_lossy()).to_string();
    let meta = std::fs::metadata(&resolved)
        .map_err(|e| ProjectError(format!("無法讀取檔案：{e}")))?;
    if meta.len() > crate::mcp::relay::MAX_SEND_FILE_BYTES {
        return Err(ProjectError("檔案超過 50 MiB。".to_string()));
    }
    let rows = list_all(pool).await?;
    let under_enabled = rows.iter().any(|row| {
        if !row.enabled {
            return false;
        }
        resolve_path(&row.path)
            .ok()
            .is_some_and(|root| is_under_project_root(&display, &root))
    });
    if !under_enabled {
        return Err(ProjectError("路徑不在任何已啟用的專案內。".to_string()));
    }
    Ok(display)
}

pub async fn add(
    pool: &SqlitePool,
    name: &str,
    path: &str,
    writable: bool,
    description: &str,
) -> Result<String, ProjectError> {
    let name = name.trim();
    if name.is_empty() {
        return Err(ProjectError("name 不能是空的。".to_string()));
    }
    let resolved = resolve_path(path)?;

    sqlx::query("INSERT INTO projects (name, path, writable, description) VALUES (?, ?, ?, ?)")
        .bind(name)
        .bind(&resolved)
        .bind(writable as i64)
        .bind(description)
        .execute(pool)
        .await
        .map_err(|e| {
            if is_unique_violation(&e) {
                ProjectError(format!("已經有一個專案叫 {name:?} 了。"))
            } else {
                ProjectError(e.to_string())
            }
        })?;

    let mode_line = if writable {
        "  可寫：agent 可以改檔也可以跑任意指令。"
    } else {
        "  唯讀：agent 只能讀跟分析。要放開用 `project writable`。"
    };
    Ok(format!("已註冊 {name} → {resolved}\n{mode_line}"))
}

/// 管理員列表：含停用列，aliases 已解成字串陣列。
pub async fn list_all(pool: &SqlitePool) -> Result<Vec<ProjectRow>, ProjectError> {
    let rows = sqlx::query(
        "SELECT id, name, path, aliases, writable, enabled, description, system_prompt \
         FROM projects ORDER BY name",
    )
        .fetch_all(pool)
        .await
        .map_err(|e| ProjectError(e.to_string()))?;
    Ok(rows.into_iter().map(project_row_from).collect())
}

pub async fn create(pool: &SqlitePool, write: &ProjectWrite) -> Result<i64, ProjectError> {
    let name = write.name.trim();
    if name.is_empty() {
        return Err(ProjectError("name 不能是空的。".to_string()));
    }
    let resolved = resolve_path(&write.path)?;
    let aliases = encode_aliases(&write.aliases);
    let prompt = write
        .system_prompt
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty());
    let id = sqlx::query_scalar::<_, i64>(
        "INSERT INTO projects (name, path, aliases, writable, description, enabled, system_prompt) \
         VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id",
    )
    .bind(name)
    .bind(&resolved)
    .bind(aliases)
    .bind(write.writable as i64)
    .bind(&write.description)
    .bind(write.enabled as i64)
    .bind(prompt)
    .fetch_one(pool)
    .await
    .map_err(|e| map_write_err(e, name))?;
    Ok(id)
}

pub async fn update(
    pool: &SqlitePool,
    id: i64,
    write: &ProjectWrite,
) -> Result<(), ProjectError> {
    let name = write.name.trim();
    if name.is_empty() {
        return Err(ProjectError("name 不能是空的。".to_string()));
    }
    let resolved = resolve_path(&write.path)?;
    let aliases = encode_aliases(&write.aliases);
    let prompt = write
        .system_prompt
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty());
    let result = sqlx::query(
        "UPDATE projects SET name = ?, path = ?, aliases = ?, writable = ?, description = ?, \
         enabled = ?, system_prompt = ? WHERE id = ?",
    )
    .bind(name)
    .bind(&resolved)
    .bind(aliases)
    .bind(write.writable as i64)
    .bind(&write.description)
    .bind(write.enabled as i64)
    .bind(prompt)
    .bind(id)
    .execute(pool)
    .await
    .map_err(|e| map_write_err(e, name))?;
    if result.rows_affected() == 0 {
        return Err(not_found_id(id));
    }
    Ok(())
}

pub async fn remove_by_id(pool: &SqlitePool, id: i64) -> Result<(), ProjectError> {
    let result = sqlx::query("DELETE FROM projects WHERE id = ?")
        .bind(id)
        .execute(pool)
        .await
        .map_err(|e| ProjectError(e.to_string()))?;
    if result.rows_affected() == 0 {
        return Err(not_found_id(id));
    }
    Ok(())
}

fn map_write_err(err: sqlx::Error, name: &str) -> ProjectError {
    if is_unique_violation(&err) {
        ProjectError(format!("已經有一個專案叫 {name:?} 了。"))
    } else {
        ProjectError(err.to_string())
    }
}

pub async fn listing(pool: &SqlitePool) -> Result<String, ProjectError> {
    let rows = sqlx::query(
        "SELECT name, path, writable, enabled, description FROM projects ORDER BY name",
    )
    .fetch_all(pool)
    .await
    .map_err(|e| ProjectError(e.to_string()))?;
    if rows.is_empty() {
        return Ok("還沒有註冊任何專案。".to_string());
    }
    let lines: Vec<String> = rows
        .iter()
        .map(|row| {
            let name: String = row.get("name");
            let path: String = row.get("path");
            let writable: i64 = row.get("writable");
            let enabled: i64 = row.get("enabled");
            let description: String = row.get("description");
            let mode = if writable != 0 { "可寫" } else { "唯讀" };
            let disabled_tag = if enabled == 0 { " [停用]" } else { "" };
            let desc_suffix = if description.is_empty() {
                String::new()
            } else {
                format!("  ({description})")
            };
            format!("{name:<16} {mode}{disabled_tag}  {path}{desc_suffix}")
        })
        .collect();
    Ok(lines.join("\n"))
}

pub async fn set_writable(
    pool: &SqlitePool,
    name: &str,
    value: bool,
) -> Result<String, ProjectError> {
    let result = sqlx::query("UPDATE projects SET writable = ? WHERE lower(name) = lower(?)")
        .bind(value as i64)
        .bind(name)
        .execute(pool)
        .await
        .map_err(|e| ProjectError(e.to_string()))?;
    if result.rows_affected() == 0 {
        return Err(not_found(name));
    }
    let hint = "\n若大腦還記得舊權限，打 /reset 清脈絡。";
    if value {
        Ok(format!(
            "{name} 現在可寫——agent 在這個專案裡可以改檔並執行任意指令。{hint}"
        ))
    } else {
        Ok(format!("{name} 現在唯讀。{hint}"))
    }
}

pub async fn set_system_prompt(
    pool: &SqlitePool,
    name: &str,
    text: &str,
) -> Result<String, ProjectError> {
    let value = if text.is_empty() { None } else { Some(text) };
    let result = sqlx::query("UPDATE projects SET system_prompt = ? WHERE lower(name) = lower(?)")
        .bind(value)
        .bind(name)
        .execute(pool)
        .await
        .map_err(|e| ProjectError(e.to_string()))?;
    if result.rows_affected() == 0 {
        return Err(not_found(name));
    }
    if value.is_none() {
        Ok(format!("{name} 的 project system prompt 已清除。"))
    } else {
        Ok(format!("{name} 的 project system prompt 已設定。"))
    }
}

pub async fn remove(pool: &SqlitePool, name: &str) -> Result<String, ProjectError> {
    // schedules.project_id：ON DELETE SET NULL。
    let result = sqlx::query("DELETE FROM projects WHERE lower(name) = lower(?)")
        .bind(name)
        .execute(pool)
        .await
        .map_err(|e| ProjectError(e.to_string()))?;
    if result.rows_affected() == 0 {
        return Err(not_found(name));
    }
    Ok(format!("已移除 {name}。相關的排程下次觸發時會自動停用。"))
}

fn is_unique_violation(err: &sqlx::Error) -> bool {
    matches!(err, sqlx::Error::Database(db_err) if db_err.is_unique_violation())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;

    async fn open_second_pool(path: &std::path::Path) -> SqlitePool {
        use sqlx::sqlite::{SqliteConnectOptions, SqlitePoolOptions};
        SqlitePoolOptions::new()
            .max_connections(5)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(path)
                    .create_if_missing(true)
                    .foreign_keys(true),
            )
            .await
            .unwrap()
    }

    /// 先用 `Store::connect` 套用 schema，再開第二條 pool 操作，
    /// 對應 Python 版 telebrain 主程式（`Store`）跟 `/project` 指令（獨立 connection）分開的架構。
    async fn setup() -> (std::path::PathBuf, SqlitePool) {
        let dir =
            std::env::temp_dir().join(format!("telebrain-projects-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("test.db");
        let store = Store::connect(&db_path).await.unwrap();
        store.close().await;
        let pool = open_second_pool(&db_path).await;
        (dir, pool)
    }

    #[tokio::test]
    async fn add_成功註冊並回傳確認訊息() {
        let (dir, pool) = setup().await;
        let target = dir.join("myproj");
        std::fs::create_dir_all(&target).unwrap();
        let msg = add(&pool, "myproj", target.to_str().unwrap(), false, "")
            .await
            .unwrap();
        assert!(msg.contains("已註冊 myproj"));
        assert!(msg.contains("唯讀"));
    }

    #[tokio::test]
    async fn add_目錄不存在時回錯誤() {
        let (_dir, pool) = setup().await;
        let err = add(&pool, "nope", "/definitely/does/not/exist", false, "")
            .await
            .unwrap_err();
        assert!(err.0.contains("不是一個存在的目錄"));
    }

    #[tokio::test]
    async fn add_重複名稱時回錯誤() {
        let (dir, pool) = setup().await;
        let target = dir.join("dup");
        std::fs::create_dir_all(&target).unwrap();
        add(&pool, "dup", target.to_str().unwrap(), false, "")
            .await
            .unwrap();
        let err = add(&pool, "dup", target.to_str().unwrap(), false, "")
            .await
            .unwrap_err();
        assert!(err.0.contains("已經有一個專案叫"));
    }

    #[tokio::test]
    async fn set_writable_查無專案時回錯誤() {
        let (_dir, pool) = setup().await;
        let err = set_writable(&pool, "nope", true).await.unwrap_err();
        assert!(err.0.contains("找不到專案"));
    }

    #[tokio::test]
    async fn set_writable_成功切換() {
        let (dir, pool) = setup().await;
        let target = dir.join("p");
        std::fs::create_dir_all(&target).unwrap();
        add(&pool, "p", target.to_str().unwrap(), false, "")
            .await
            .unwrap();
        let msg = set_writable(&pool, "p", true).await.unwrap();
        assert!(msg.contains("現在可寫"));
    }

    #[tokio::test]
    async fn set_system_prompt_設定與清除() {
        let (dir, pool) = setup().await;
        let target = dir.join("p");
        std::fs::create_dir_all(&target).unwrap();
        add(&pool, "p", target.to_str().unwrap(), false, "")
            .await
            .unwrap();
        let msg = set_system_prompt(&pool, "p", "hello").await.unwrap();
        assert!(msg.contains("已設定"));
        let msg = set_system_prompt(&pool, "p", "").await.unwrap();
        assert!(msg.contains("已清除"));
    }

    #[tokio::test]
    async fn remove_查無專案時回錯誤() {
        let (_dir, pool) = setup().await;
        let err = remove(&pool, "nope").await.unwrap_err();
        assert!(err.0.contains("找不到專案"));
    }

    #[tokio::test]
    async fn listing_沒有專案時的訊息() {
        let (_dir, pool) = setup().await;
        let msg = listing(&pool).await.unwrap();
        assert_eq!(msg, "還沒有註冊任何專案。");
    }

    #[tokio::test]
    async fn list_all_含停用列與aliases_enabled_system_prompt() {
        let (dir, pool) = setup().await;
        let crm = dir.join("crm");
        let old = dir.join("old");
        std::fs::create_dir_all(&crm).unwrap();
        std::fs::create_dir_all(&old).unwrap();
        add(&pool, "crm", crm.to_str().unwrap(), false, "客戶")
            .await
            .unwrap();
        add(&pool, "old", old.to_str().unwrap(), false, "")
            .await
            .unwrap();
        sqlx::query(
            "UPDATE projects SET enabled = 0, aliases = ?, system_prompt = ? WHERE name = 'old'",
        )
        .bind(r#"["legacy"]"#)
        .bind("舊專案提示")
        .execute(&pool)
        .await
        .unwrap();

        let rows = list_all(&pool).await.unwrap();
        assert_eq!(rows.len(), 2);
        let crm_row = rows.iter().find(|r| r.name == "crm").unwrap();
        assert!(crm_row.enabled);
        assert_eq!(crm_row.description, "客戶");
        assert!(crm_row.aliases.is_empty());
        assert_eq!(crm_row.system_prompt, None);
        let old_row = rows.iter().find(|r| r.name == "old").unwrap();
        assert!(!old_row.enabled);
        assert_eq!(old_row.aliases, vec!["legacy".to_string()]);
        assert_eq!(old_row.system_prompt.as_deref(), Some("舊專案提示"));
    }

    #[tokio::test]
    async fn update_可改name_path_writable_enabled_且拒絕壞path與重複name() {
        let (dir, pool) = setup().await;
        let a = dir.join("a");
        let b = dir.join("b");
        std::fs::create_dir_all(&a).unwrap();
        std::fs::create_dir_all(&b).unwrap();
        add(&pool, "crm", a.to_str().unwrap(), false, "")
            .await
            .unwrap();
        add(&pool, "other", b.to_str().unwrap(), false, "")
            .await
            .unwrap();
        let id = list_all(&pool)
            .await
            .unwrap()
            .into_iter()
            .find(|r| r.name == "crm")
            .unwrap()
            .id;
        let new_path = b.to_str().unwrap();
        update(
            &pool,
            id,
            &ProjectWrite {
                name: "crm-tool".into(),
                path: new_path.into(),
                writable: true,
                enabled: false,
                description: "改過".into(),
                aliases: vec!["crm".into()],
                system_prompt: Some("hi".into()),
            },
        )
        .await
        .unwrap();
        let row = list_all(&pool)
            .await
            .unwrap()
            .into_iter()
            .find(|r| r.id == id)
            .unwrap();
        assert_eq!(row.name, "crm-tool");
        assert!(row.writable);
        assert!(!row.enabled);
        assert_eq!(row.description, "改過");
        assert_eq!(row.aliases, vec!["crm".to_string()]);
        assert_eq!(row.system_prompt.as_deref(), Some("hi"));
        assert_eq!(row.path, resolve_path(new_path).unwrap());

        let missing_err = update(
            &pool,
            id,
            &ProjectWrite {
                name: "crm-tool".into(),
                path: "/definitely/does/not/exist".into(),
                writable: true,
                enabled: false,
                description: "改過".into(),
                aliases: vec!["crm".into()],
                system_prompt: Some("hi".into()),
            },
        )
        .await
        .unwrap_err();
        assert!(missing_err.0.contains("不是一個存在的目錄"));
        let unchanged = list_all(&pool)
            .await
            .unwrap()
            .into_iter()
            .find(|r| r.id == id)
            .unwrap();
        assert_eq!(unchanged.name, "crm-tool");
        assert!(unchanged.writable);

        let dup = update(
            &pool,
            id,
            &ProjectWrite {
                name: "other".into(),
                path: new_path.into(),
                writable: true,
                enabled: false,
                description: String::new(),
                aliases: vec![],
                system_prompt: None,
            },
        )
        .await
        .unwrap_err();
        assert!(dup.0.contains("已經有一個專案叫"));
    }
}
