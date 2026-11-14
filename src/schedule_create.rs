use chrono::{DateTime, Utc};

use crate::db::userdata::UserDataStore;
use crate::schedules::next_after;

pub struct NewSchedule<'a> {
    pub title: &'a str,
    pub kind: &'a str,
    pub prompt: &'a str,
    pub cron: &'a str,
    pub is_recurring: bool,
    pub sphere: &'a str,
    pub chat_id: &'a str,
    pub message_thread_id: Option<&'a str>,
    pub project: Option<&'a str>,
    pub agent_type: Option<&'a str>,
    pub agent_model: Option<&'a str>,
}

#[derive(Debug)]
pub struct ValidatedSchedule {
    pub title: String,
    pub kind: String,
    pub prompt: String,
    pub cron: String,
    pub is_recurring: bool,
    pub next_run: String,
    pub sphere: String,
    pub chat_id: String,
    pub message_thread_id: Option<String>,
    pub project_id: Option<i64>,
    pub agent_type: Option<String>,
    pub agent_model: Option<String>,
}

pub fn validate_schedule_rule(
    cron: &str,
    is_recurring: bool,
    timezone: &str,
    now: DateTime<Utc>,
) -> Result<(String, String), String> {
    let cron = cron.trim();
    if cron.is_empty() {
        return Err("錯誤：cron 不能是空的。".to_string());
    }
    let next = match next_after(is_recurring, cron, timezone, now) {
        Ok(v) => v,
        Err(crate::schedules::BadSchedule(msg)) => return Err(format!("錯誤：{msg}")),
    };
    let Some(next) = next else {
        return Err(format!(
            "錯誤：{cron:?} 已經過去了，排這個時間永遠不會觸發。"
        ));
    };
    Ok((cron.to_string(), next))
}

pub async fn validate_new_schedule(
    input: NewSchedule<'_>,
    store: &UserDataStore,
    agents: &[String],
    timezone: &str,
    now: DateTime<Utc>,
) -> Result<ValidatedSchedule, String> {
    let title = input.title.trim();
    let prompt = input.prompt.trim();
    let chat_id = input.chat_id.trim();
    if chat_id.is_empty() {
        return Err("錯誤：chat_id 不能是空的。".to_string());
    }
    if title.is_empty() {
        return Err("錯誤：title 不能是空的。".to_string());
    }
    if prompt.is_empty() {
        return Err("錯誤：prompt 不能是空的。".to_string());
    }
    let (cron, next_run) = validate_schedule_rule(input.cron, input.is_recurring, timezone, now)?;
    if !["static", "agent"].contains(&input.kind) {
        return Err(format!("錯誤：kind 只能是 {:?}。", ["static", "agent"]));
    }
    if !["personal", "work"].contains(&input.sphere) {
        return Err(format!("錯誤：sphere 只能是 {:?}。", ["personal", "work"]));
    }

    let (agent_type, agent_model, project_id) = if input.kind == "static" {
        validate_static_fields(input.agent_type, input.agent_model, input.project)?;
        (None, None, None)
    } else {
        let Some(agent_type) = input.agent_type.filter(|value| !value.is_empty()) else {
            return Err("錯誤：kind=agent 時必須指定 agent_type。".to_string());
        };
        if !agents.iter().any(|agent| agent == agent_type) {
            return Err(format!(
                "錯誤：沒有 {agent_type:?} 這個 agent。可用的是：{agents:?}"
            ));
        }
        let project_id = match input.project {
            None => None,
            Some(name) => {
                if name.is_empty() {
                    return Err("錯誤：要指定 project。先用 project_list 看有哪些。".to_string());
                }
                match store.find_project(name).await {
                    Ok(Some(project)) => Some(project.id),
                    Ok(None) => {
                        let available: Vec<String> = store
                            .list_projects()
                            .await
                            .unwrap_or_default()
                            .into_iter()
                            .map(|project| project.name)
                            .collect();
                        let shown = if available.is_empty() {
                            "（一個都沒有）".to_string()
                        } else {
                            format!("{available:?}")
                        };
                        return Err(format!(
                            "錯誤：沒有註冊過的專案叫 {name:?}。有的是：{shown}"
                        ));
                    }
                    Err(err) => return Err(format!("錯誤：{err}")),
                }
            }
        };
        (
            Some(agent_type.to_string()),
            input.agent_model.map(str::to_string),
            project_id,
        )
    };

    Ok(ValidatedSchedule {
        title: title.to_string(),
        kind: input.kind.to_string(),
        prompt: prompt.to_string(),
        cron: cron.to_string(),
        is_recurring: input.is_recurring,
        next_run,
        sphere: input.sphere.to_string(),
        chat_id: chat_id.to_string(),
        message_thread_id: input.message_thread_id.map(str::to_string),
        project_id,
        agent_type,
        agent_model,
    })
}

fn validate_static_fields(
    agent_type: Option<&str>,
    agent_model: Option<&str>,
    project: Option<&str>,
) -> Result<(), String> {
    if agent_type.is_some() || agent_model.is_some() || project.is_some() {
        return Err(
            "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。".to_string(),
        );
    }
    Ok(())
}

pub async fn create_schedule(
    store: &UserDataStore,
    schedule: &ValidatedSchedule,
) -> Result<i64, String> {
    store
        .add_schedule(
            &schedule.title,
            &schedule.kind,
            &schedule.prompt,
            &schedule.cron,
            schedule.is_recurring,
            &schedule.next_run,
            &schedule.chat_id,
            schedule.message_thread_id.as_deref(),
            &schedule.sphere,
            schedule.project_id,
            schedule.agent_type.as_deref(),
            schedule.agent_model.as_deref(),
            None,
        )
        .await
        .map_err(|err| err.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::TimeZone;

    async fn store() -> UserDataStore {
        let path = std::env::temp_dir().join(format!(
            "telebrain-schedule-create-{}.db",
            uuid::Uuid::new_v4()
        ));
        let store = crate::db::store::Store::connect(&path).await.unwrap();
        UserDataStore::new(store.pool().clone())
    }

    fn input<'a>(
        kind: &'a str,
        agent_type: Option<&'a str>,
        cron: &'a str,
        recurring: bool,
    ) -> NewSchedule<'a> {
        NewSchedule {
            title: "提醒",
            kind,
            prompt: "內容",
            cron,
            is_recurring: recurring,
            sphere: "personal",
            chat_id: "-100",
            message_thread_id: None,
            project: None,
            agent_type,
            agent_model: None,
        }
    }

    #[test]
    fn static_schedule_rejects_agent_fields() {
        let result = validate_static_fields(Some("agent"), None, None);
        assert_eq!(
            result.unwrap_err(),
            "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。"
        );
    }

    #[tokio::test]
    async fn rejects_unknown_agent() {
        let store = store().await;
        let error = validate_new_schedule(
            input("agent", Some("missing"), "0 9 * * *", true),
            &store,
            &[],
            "UTC",
            Utc::now(),
        )
        .await
        .unwrap_err();
        assert!(error.contains("沒有 \"missing\" 這個 agent"), "{error}");
    }

    #[tokio::test]
    async fn rejects_expired_one_time_schedule() {
        let store = store().await;
        let now = Utc.with_ymd_and_hms(2026, 11, 1, 0, 0, 0).unwrap();
        let error = validate_new_schedule(
            input("static", None, "2026-10-01 09:00", false),
            &store,
            &[],
            "UTC",
            now,
        )
        .await
        .unwrap_err();
        assert!(error.contains("已經過去了"), "{error}");
    }

    #[tokio::test]
    async fn rejects_invalid_cron() {
        let store = store().await;
        let error = validate_new_schedule(
            input("static", None, "61 9 * * *", true),
            &store,
            &[],
            "UTC",
            Utc::now(),
        )
        .await
        .unwrap_err();
        assert!(error.contains("cron 規格看不懂"), "{error}");
    }
}
