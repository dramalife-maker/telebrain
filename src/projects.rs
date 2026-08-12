//! 專案註冊。僅人手操作（`/project` 指令）；無對應 MCP 寫入工具。
//!
//! 對應 Python 版 `projects.py`。`next_proposal`/`decide_proposal`
//! （`project_proposals` 表）留到 M6 MCP server 實作 `project_propose`
//! 工具時再一起加，這裡先做 `/project` 指令實際會用到的部分。

use sqlx::Row;
use sqlx::sqlite::SqlitePool;

#[derive(Debug, thiserror::Error)]
#[error("{0}")]
pub struct ProjectError(pub String);

fn not_found(name: &str) -> ProjectError {
    ProjectError(format!("找不到專案 {name:?}。"))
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
}
