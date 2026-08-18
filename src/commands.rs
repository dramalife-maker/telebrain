//! 聊天軟體上的指令。
//!
//! 對應 Python 版 `commands.py`。`/` 開頭由這裡確定性解析，不進大腦。
//! writable 由人手路徑（slash `/project writable` 或桌面專案工具）切換；MCP 不能寫。

use crate::projects;
use sqlx::sqlite::SqlitePool;

pub const USAGE: &str = "可用指令：

/project list
/project add <名稱> <路徑>
/project writable <名稱> on|off
/project system <名稱> <文字>
/project remove <名稱>
/project switch <名稱>|none
  切換目前 chat/thread 的專案並重建 session（保留 agent 綁定；none 清除）
/task [--agent <名稱>] [說明]
  在目前這個聊天開新 topic（不能指定其他聊天；私聊需 bot 已開 topics mode）
/close
  結束目前 topic（超群關閉；私聊刪除 topic 與訊息；不可用於 General／home）
/agent <名稱>
  切換目前 chat/thread 的 agent 並重建 session（保留專案綁定）
/system [文字]
  設定目前 chat/thread 的 system prompt（空文字清除）
/reset
  重載目前 chat/thread 對應的 session
/remember add [--global] <文字>
  新增一筆長期記憶（預設綁目前 chat/thread；--global 寫全域）
/remember list
  列出可見的長期記憶（全域 + 目前 chat/thread）
/remember update <id> <文字>
  更新一筆可見的長期記憶內容（不改範圍）
/remember remove <id>
  刪除一筆可見的長期記憶
/bypass on|off
  全域跳過權限詢問，重開會重置

其他訊息都會交給我。";

pub const RESET_USAGE: &str = "用法：/reset";
pub const CLOSE_USAGE: &str = "用法：/close（必須在非 home 的 topic 內下，無參數）";
pub const CLOSE_HOME_REJECTED: &str = "不可關閉主場（General／home thread）。";
pub const BYPASS_USAGE: &str = "用法：/bypass on|off";
pub const TASK_USAGE: &str = "用法：/task [--agent <名稱>] [說明]（開在目前這個聊天）";
pub const AGENT_USAGE: &str = "用法：/agent <名稱>";
pub const SYSTEM_USAGE: &str = "用法：/system [文字]";
pub const PROJECT_SWITCH_USAGE: &str = "用法：/project switch <名稱>|none";
pub const REMEMBER_USAGE: &str =
    "用法：/remember add [--global] <文字> | list | update <id> <文字> | remove <id>";

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TaskCommand {
    pub agent: Option<String>,
    pub description: String,
}

/// `take_*` 函式的通用結果：辨識出指令、辨識出但參數錯誤、或不是這個指令。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Take<T> {
    Ok(T),
    Usage,
    NotMatched,
}

impl<T> Take<T> {
    pub fn ok(self) -> Option<T> {
        match self {
            Take::Ok(v) => Some(v),
            _ => None,
        }
    }
    pub fn is_usage(&self) -> bool {
        matches!(self, Take::Usage)
    }
}

pub fn looks_like_command(text: &str) -> bool {
    text.trim_start().starts_with('/')
}

/// 簡化版 `shlex.split(posix=False)` + 去引號：保留 Windows 反斜線，
/// 引號可出現在 token 中間，收尾引號沒對齊時回 `None`。
fn parts(text: &str) -> Option<Vec<String>> {
    let mut tokens = Vec::new();
    let mut chars = text.trim().chars().peekable();
    loop {
        while matches!(chars.peek(), Some(c) if c.is_whitespace()) {
            chars.next();
        }
        if chars.peek().is_none() {
            break;
        }
        let mut token = String::new();
        let mut quote: Option<char> = None;
        while let Some(&c) = chars.peek() {
            if let Some(q) = quote {
                if c == q {
                    quote = None;
                    chars.next();
                } else {
                    token.push(c);
                    chars.next();
                }
            } else if c == '"' || c == '\'' {
                quote = Some(c);
                chars.next();
            } else if c.is_whitespace() {
                break;
            } else {
                token.push(c);
                chars.next();
            }
        }
        if quote.is_some() {
            return None;
        }
        tokens.push(token);
    }
    Some(tokens)
}

fn verb(first: &str) -> String {
    first
        .trim_start_matches('/')
        .split('@')
        .next()
        .unwrap_or("")
        .to_lowercase()
}

/// 辨識 --agent；含 Telegram 常見的 —agent／–agent（一個 dash 取代兩個減號）。
fn is_agent_flag(token: &str) -> bool {
    let normalized: String = token
        .chars()
        .map(|c| match c {
            '\u{2014}' | '\u{2013}' | '\u{2212}' => '-',
            other => other,
        })
        .collect();
    normalized == "--agent" || normalized == "-agent"
}

/// 辨識 /reset：'do' 執行、'usage' 參數錯、None 不是 reset。
///
/// 副作用（重開 session）由呼叫端（App/Brain）處理，不在這裡。
pub fn take_reset(text: &str) -> Take<()> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "reset" {
        return Take::NotMatched;
    }
    if parts.len() > 1 {
        Take::Usage
    } else {
        Take::Ok(())
    }
}

/// 辨識 /close：無參數；副作用由呼叫端處理。
pub fn take_close(text: &str) -> Take<()> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "close" {
        return Take::NotMatched;
    }
    if parts.len() > 1 {
        Take::Usage
    } else {
        Take::Ok(())
    }
}

/// `/close` 目標是否允許：須有 topic `thread_id`，且不是主場（General／home）。
pub fn topic_close_allowed(thread_id: Option<&str>, is_main_chat: bool) -> bool {
    thread_id.is_some() && !is_main_chat
}

/// 辨識 /bypass on|off：'on'/'off' 切換、'usage' 參數錯、None 不是 bypass。
///
/// 副作用（切換全域旗標）由呼叫端處理，不在這裡。
pub fn take_bypass(text: &str) -> Take<bool> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "bypass" {
        return Take::NotMatched;
    }
    let args = &parts[1..];
    if args.len() == 1 {
        match args[0].to_lowercase().as_str() {
            "on" => return Take::Ok(true),
            "off" => return Take::Ok(false),
            _ => {}
        }
    }
    Take::Usage
}

/// 辨識 /task [--agent <名稱>] [說明]。
///
/// `--agent` 必須緊接在 /task 之後；其餘位置視為說明文字。
pub fn take_task(text: &str, agent_names: &[&str]) -> Take<TaskCommand> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "task" {
        return Take::NotMatched;
    }
    let mut rest = &parts[1..];
    let mut agent: Option<String> = None;
    if let Some(head) = rest.first() {
        if is_agent_flag(head) {
            if rest.len() < 2 {
                return Take::Usage;
            }
            let candidate = &rest[1];
            if !agent_names.contains(&candidate.as_str()) {
                return Take::Usage;
            }
            agent = Some(candidate.clone());
            rest = &rest[2..];
        }
    }
    Take::Ok(TaskCommand {
        agent,
        description: rest.join(" ").trim().to_string(),
    })
}

/// 無效 --agent 時回給使用者的用法（含目前可用 agent）。
pub fn task_usage(agent_names: &[&str]) -> String {
    let mut names: Vec<&str> = agent_names.to_vec();
    names.sort();
    let available = if names.is_empty() {
        "（沒有）".to_string()
    } else {
        names.join(", ")
    };
    format!("{TASK_USAGE}\n可用 agent：{available}")
}

/// 辨識 /agent <名稱>：回傳合法名稱、'usage'、或 None（不是 agent）。
pub fn take_agent(text: &str, agent_names: &[&str]) -> Take<String> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "agent" {
        return Take::NotMatched;
    }
    let args = &parts[1..];
    if args.len() != 1 {
        return Take::Usage;
    }
    if !agent_names.contains(&args[0].as_str()) {
        return Take::Usage;
    }
    Take::Ok(args[0].clone())
}

/// 無效 /agent 時回給使用者的用法（含目前可用 agent）。
pub fn agent_usage(agent_names: &[&str]) -> String {
    let mut names: Vec<&str> = agent_names.to_vec();
    names.sort();
    let available = if names.is_empty() {
        "（沒有）".to_string()
    } else {
        names.join(", ")
    };
    format!("{AGENT_USAGE}\n可用 agent：{available}")
}

/// 辨識 /project switch <名稱>：合法名稱、'none'、'usage'、或 None。
///
/// `none`（大小寫不拘）是清除專案綁定的 sentinel，不需出現在 project_names。
pub fn take_project_switch(text: &str, project_names: &[&str]) -> Take<String> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "project" {
        return Take::NotMatched;
    }
    if parts.len() < 2 || parts[1].to_lowercase() != "switch" {
        return Take::NotMatched;
    }
    let args = &parts[2..];
    if args.len() != 1 {
        return Take::Usage;
    }
    let name = &args[0];
    if name.to_lowercase() == "none" {
        return Take::Ok("none".to_string());
    }
    match project_names
        .iter()
        .find(|n| n.to_lowercase() == name.to_lowercase())
    {
        Some(matched) => Take::Ok(matched.to_string()),
        None => Take::Usage,
    }
}

/// 無效 /project switch 時回給使用者的用法（含目前可用專案）。
pub fn project_switch_usage(project_names: &[&str]) -> String {
    let mut names: Vec<&str> = project_names.to_vec();
    names.sort();
    let available = if names.is_empty() {
        "（沒有）".to_string()
    } else {
        names.join(", ")
    };
    format!("{PROJECT_SWITCH_USAGE}\n可用專案：{available}")
}

/// 辨識 /system [文字]：回傳 trim 後文字（空字串＝清除）、或 None（不是 system）。
pub fn take_system(text: &str) -> Option<String> {
    if !looks_like_command(text) {
        return None;
    }
    let parts = parts(text)?;
    let first = parts.first()?;
    if verb(first) != "system" {
        return None;
    }
    Some(parts[1..].join(" ").trim().to_string())
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum RememberCmd {
    Add { content: String, global: bool },
    List,
    Update { id: i64, content: String },
    Remove(i64),
}

/// 辨識 /remember add|list|update|remove；`add` 可帶 `--global`。
pub fn take_remember(text: &str) -> Take<RememberCmd> {
    if !looks_like_command(text) {
        return Take::NotMatched;
    }
    let Some(parts) = parts(text) else {
        return Take::NotMatched;
    };
    let Some(first) = parts.first() else {
        return Take::NotMatched;
    };
    if verb(first) != "remember" {
        return Take::NotMatched;
    }
    let args = &parts[1..];
    let Some(action) = args.first() else {
        return Take::Usage;
    };
    match action.to_lowercase().as_str() {
        "list" if args.len() == 1 => Take::Ok(RememberCmd::List),
        "add" if args.len() >= 2 => {
            let mut rest = &args[1..];
            let mut global = false;
            if rest.first().map(|s| s.as_str()) == Some("--global") {
                global = true;
                rest = &rest[1..];
            }
            let content = rest.join(" ").trim().to_string();
            if content.is_empty() {
                Take::Usage
            } else {
                Take::Ok(RememberCmd::Add { content, global })
            }
        }
        "update" if args.len() >= 3 => match args[1].parse::<i64>() {
            Ok(id) => {
                let content = args[2..].join(" ").trim().to_string();
                if content.is_empty() {
                    Take::Usage
                } else {
                    Take::Ok(RememberCmd::Update { id, content })
                }
            }
            Err(_) => Take::Usage,
        },
        "remove" if args.len() == 2 => match args[1].parse::<i64>() {
            Ok(id) => Take::Ok(RememberCmd::Remove(id)),
            Err(_) => Take::Usage,
        },
        _ => Take::Usage,
    }
}

/// 執行一則 `/project ...` 指令，回傳要送回去的文字。
///
/// 呼叫端要先用 `looks_like_command` 判斷，且已經在 `_route` 排除掉
/// reset/bypass/agent/project switch/task/system/remember——這裡只剩 `/project add|list|writable|system|remove`
/// 與未知指令的 fallback。
pub async fn run(pool: &SqlitePool, text: &str) -> String {
    let Some(parts) = parts(text) else {
        return format!("指令解析失敗（引號沒對齊？）：{}", parse_error(text));
    };
    let Some(first) = parts.first() else {
        return USAGE.to_string();
    };
    let v = verb(first);
    let args = &parts[1..];

    match v.as_str() {
        "help" | "start" => return USAGE.to_string(),
        "reset" => return RESET_USAGE.to_string(),
        "close" => return CLOSE_USAGE.to_string(),
        "bypass" => return BYPASS_USAGE.to_string(),
        "task" => return TASK_USAGE.to_string(),
        "agent" => return AGENT_USAGE.to_string(),
        "system" => return SYSTEM_USAGE.to_string(),
        "remember" => return REMEMBER_USAGE.to_string(),
        "project" => {}
        _ => return format!("不認得的指令 /{v}。\n\n{USAGE}"),
    }

    match run_project(pool, args).await {
        Ok(msg) => msg,
        Err(err) => format!("錯誤：{err}"),
    }
}

async fn run_project(pool: &SqlitePool, args: &[String]) -> Result<String, projects::ProjectError> {
    let Some(action) = args.first() else {
        return Ok(USAGE.to_string());
    };
    let rest = &args[1..];

    match action.to_lowercase().as_str() {
        "list" => projects::listing(pool).await,
        "add" => {
            let writable = rest.iter().any(|a| a == "--writable");
            let rest: Vec<&String> = rest.iter().filter(|a| a.as_str() != "--writable").collect();
            if rest.len() < 2 {
                return Ok("用法：/project add <名稱> <路徑> [--writable]".to_string());
            }
            let name = rest[0];
            let path = rest[1..]
                .iter()
                .map(|s| s.as_str())
                .collect::<Vec<_>>()
                .join(" ");
            projects::add(pool, name, &path, writable, "").await
        }
        "writable" => {
            if rest.len() != 2 || !matches!(rest[1].to_lowercase().as_str(), "on" | "off") {
                return Ok("用法：/project writable <名稱> on|off".to_string());
            }
            projects::set_writable(pool, &rest[0], rest[1].to_lowercase() == "on").await
        }
        "system" => {
            if rest.len() < 2 {
                return Ok("用法：/project system <名稱> <文字>".to_string());
            }
            let text = rest[1..].join(" ");
            projects::set_system_prompt(pool, &rest[0], &text).await
        }
        "remove" => {
            if rest.len() != 1 {
                return Ok("用法：/project remove <名稱>".to_string());
            }
            projects::remove(pool, &rest[0]).await
        }
        other => Ok(format!("不認得的動作 {other:?}。\n\n{USAGE}")),
    }
}

fn parse_error(text: &str) -> String {
    match parts(text) {
        None => "引號沒有正確收尾".to_string(),
        Some(_) => "未知錯誤".to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn looks_like_command_辨識開頭斜線() {
        assert!(looks_like_command("/reset"));
        assert!(looks_like_command("  /reset"));
        assert!(!looks_like_command("reset"));
        assert!(!looks_like_command(""));
    }

    #[test]
    fn take_reset_辨識指令與多餘參數() {
        assert_eq!(take_reset("/reset"), Take::Ok(()));
        assert_eq!(take_reset("/reset now"), Take::Usage);
        assert_eq!(take_reset("/reset@mybot"), Take::Ok(()));
        assert_eq!(take_reset("hello"), Take::NotMatched);
    }

    #[test]
    fn take_close_只接受無參數() {
        assert_eq!(take_close("/close"), Take::Ok(()));
        assert_eq!(take_close("/close@mybot"), Take::Ok(()));
        assert_eq!(take_close("/close now"), Take::Usage);
        assert_eq!(take_close("hello"), Take::NotMatched);
        assert_eq!(take_close("/reset"), Take::NotMatched);
    }

    #[test]
    fn topic_close_allowed_拒絕_general_與_home() {
        assert!(!topic_close_allowed(None, false));
        assert!(!topic_close_allowed(None, true));
        assert!(!topic_close_allowed(Some("42"), true));
        assert!(topic_close_allowed(Some("99"), false));
        assert!(topic_close_allowed(Some("42"), false));
    }

    #[test]
    fn take_remember_辨識_add_list_remove() {
        assert_eq!(
            take_remember("/remember add 回覆要短"),
            Take::Ok(RememberCmd::Add {
                content: "回覆要短".into(),
                global: false,
            })
        );
        assert_eq!(
            take_remember("/remember add --global 回覆要短"),
            Take::Ok(RememberCmd::Add {
                content: "回覆要短".into(),
                global: true,
            })
        );
        assert_eq!(take_remember("/remember list"), Take::Ok(RememberCmd::List));
        assert_eq!(
            take_remember("/remember update 3 回覆要更短"),
            Take::Ok(RememberCmd::Update {
                id: 3,
                content: "回覆要更短".into(),
            })
        );
        assert_eq!(
            take_remember("/remember remove 3"),
            Take::Ok(RememberCmd::Remove(3))
        );
        assert_eq!(take_remember("/remember"), Take::Usage);
        assert_eq!(take_remember("/remember remove x"), Take::Usage);
        assert_eq!(take_remember("/remember update"), Take::Usage);
        assert_eq!(take_remember("/remember update x 文字"), Take::Usage);
        assert_eq!(take_remember("/remember update 3"), Take::Usage);
        assert_eq!(take_remember("/remember add --global"), Take::Usage);
        assert_eq!(take_remember("/reset"), Take::NotMatched);
    }

    #[test]
    fn take_bypass_辨識_on_off_與非法值() {
        assert_eq!(take_bypass("/bypass on"), Take::Ok(true));
        assert_eq!(take_bypass("/bypass OFF"), Take::Ok(false));
        assert_eq!(take_bypass("/bypass"), Take::Usage);
        assert_eq!(take_bypass("/bypass maybe"), Take::Usage);
        assert_eq!(take_bypass("hi"), Take::NotMatched);
    }

    #[test]
    fn take_task_解析說明與_agent_flag() {
        let agents = ["claude-code", "cursor"];
        assert_eq!(
            take_task("/task fix the bug", &agents),
            Take::Ok(TaskCommand {
                agent: None,
                description: "fix the bug".to_string()
            })
        );
        assert_eq!(
            take_task("/task --agent cursor fix it", &agents),
            Take::Ok(TaskCommand {
                agent: Some("cursor".to_string()),
                description: "fix it".to_string()
            })
        );
        assert_eq!(
            take_task("/task \u{2014}agent cursor go", &agents),
            Take::Ok(TaskCommand {
                agent: Some("cursor".to_string()),
                description: "go".to_string()
            })
        );
        assert_eq!(take_task("/task --agent nope go", &agents), Take::Usage);
        assert_eq!(take_task("/task --agent", &agents), Take::Usage);
        assert_eq!(
            take_task("/task", &agents),
            Take::Ok(TaskCommand {
                agent: None,
                description: String::new()
            })
        );
        assert_eq!(take_task("not a command", &agents), Take::NotMatched);
    }

    #[test]
    fn take_agent_辨識合法與非法名稱() {
        let agents = ["claude-code", "cursor"];
        assert_eq!(
            take_agent("/agent cursor", &agents),
            Take::Ok("cursor".to_string())
        );
        assert_eq!(take_agent("/agent nope", &agents), Take::Usage);
        assert_eq!(take_agent("/agent", &agents), Take::Usage);
        assert_eq!(take_agent("/agent a b", &agents), Take::Usage);
        assert_eq!(take_agent("hi", &agents), Take::NotMatched);
    }

    #[test]
    fn take_project_switch_辨識名稱_none_與非法值() {
        let projects = ["CRM-Tool", "telebrain"];
        assert_eq!(
            take_project_switch("/project switch crm-tool", &projects),
            Take::Ok("CRM-Tool".to_string())
        );
        assert_eq!(
            take_project_switch("/project switch none", &projects),
            Take::Ok("none".to_string())
        );
        assert_eq!(
            take_project_switch("/project switch NONE", &projects),
            Take::Ok("none".to_string())
        );
        assert_eq!(
            take_project_switch("/project switch nope", &projects),
            Take::Usage
        );
        assert_eq!(
            take_project_switch("/project switch", &projects),
            Take::Usage
        );
        assert_eq!(
            take_project_switch("/project list", &projects),
            Take::NotMatched
        );
        assert_eq!(
            take_project_switch("/task foo", &projects),
            Take::NotMatched
        );
    }

    #[test]
    fn take_system_保留文字或清除() {
        assert_eq!(
            take_system("/system be terse"),
            Some("be terse".to_string())
        );
        assert_eq!(take_system("/system"), Some(String::new()));
        assert_eq!(take_system("hi"), None);
    }

    #[test]
    fn parts_處理引號與未收尾引號() {
        assert_eq!(
            parts("/project add \"My Project\" C:\\path").unwrap(),
            vec!["/project", "add", "My Project", "C:\\path"]
                .iter()
                .map(|s| s.to_string())
                .collect::<Vec<_>>()
        );
        assert!(parts("/project add \"unterminated").is_none());
    }

    async fn temp_pool() -> SqlitePool {
        use crate::db::store::Store;
        let dir =
            std::env::temp_dir().join(format!("telebrain-commands-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("test.db");
        let store = Store::connect(&path).await.unwrap();
        store.close().await;
        use sqlx::sqlite::{SqliteConnectOptions, SqlitePoolOptions};
        SqlitePoolOptions::new()
            .max_connections(5)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .foreign_keys(true),
            )
            .await
            .unwrap()
    }

    #[tokio::test]
    async fn run_project_list_沒有專案時的訊息() {
        let pool = temp_pool().await;
        let msg = run(&pool, "/project list").await;
        assert_eq!(msg, "還沒有註冊任何專案。");
    }

    #[tokio::test]
    async fn run_未知指令回覆提示() {
        let pool = temp_pool().await;
        let msg = run(&pool, "/whoami").await;
        assert!(msg.contains("不認得的指令"));
    }

    #[tokio::test]
    async fn run_project_add_成功並可_list() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-commands-proj-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let pool = temp_pool().await;
        let msg = run(&pool, &format!("/project add demo {}", dir.display())).await;
        assert!(msg.contains("已註冊 demo"));
        let listing = run(&pool, "/project list").await;
        assert!(listing.contains("demo"));
    }
}
