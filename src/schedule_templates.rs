//! 排程範本目錄：編譯期靜態資料，不進 DB、不用外部檔案。

/// 一筆 `kind='agent'` 排程範本。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct ScheduleTemplate {
    pub id: i64,
    pub title: &'static str,
    pub description: &'static str,
    pub schedule_summary: &'static str,
    pub cron: &'static str,
    pub is_recurring: bool,
    pub sphere: &'static str,
    pub prompt: &'static str,
}

/// 範本目錄；`id` 由作者手動指定，一經指定永不重用。
/// 正式交付為空清單；測試組建含 fixture 以覆蓋套用路徑。
#[cfg(not(test))]
pub const TEMPLATES: &[ScheduleTemplate] = &[];

/// 測試用範本 fixture（正式交付的 `TEMPLATES` 為空）。
#[cfg(test)]
pub const TEMPLATES: &[ScheduleTemplate] = &[
    ScheduleTemplate {
        id: 1,
        title: "每日晨間摘要",
        description: "每天早上整理重點",
        schedule_summary: "每天早上 8:00",
        cron: "0 8 * * *",
        is_recurring: true,
        sphere: "personal",
        prompt: "整理昨天的重點",
    },
    ScheduleTemplate {
        id: 2,
        title: "過期一次性",
        description: "一次性排程已過期",
        schedule_summary: "2020-01-01 09:00",
        cron: "2020-01-01 09:00",
        is_recurring: false,
        sphere: "work",
        prompt: "不會觸發",
    },
];

/// 依手動指定的 `id` 查找範本。
pub fn find_template(id: i64) -> Option<&'static ScheduleTemplate> {
    TEMPLATES.iter().find(|t| t.id == id)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn template_ids_皆為手動指定且不重複() {
        let mut seen = std::collections::HashSet::new();
        for t in TEMPLATES {
            assert!(seen.insert(t.id), "範本 id 不可重複：{}", t.id);
        }
    }
}
