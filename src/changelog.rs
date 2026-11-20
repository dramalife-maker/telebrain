//! 編譯期內嵌的 CHANGELOG 解析，供控制台更新紀錄 API 使用。

use serde::Serialize;

const EMBEDDED_CHANGELOG: &str = include_str!("../CHANGELOG.md");

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct ChangelogResponse {
    pub current_version: String,
    pub releases: Vec<Release>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Release {
    pub version: String,
    pub date: Option<String>,
    pub sections: Vec<Section>,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Section {
    pub title: String,
    pub items: Vec<String>,
}

/// 目前執行檔版本與內嵌 CHANGELOG 解析結果。
pub fn changelog_payload() -> ChangelogResponse {
    ChangelogResponse {
        current_version: env!("CARGO_PKG_VERSION").to_string(),
        releases: parse_changelog(EMBEDDED_CHANGELOG),
    }
}

/// 解析 Keep a Changelog 文本：略過 Unreleased 與首段說明；分類名轉中文。
pub fn parse_changelog(markdown: &str) -> Vec<Release> {
    let mut releases = Vec::new();
    let mut current: Option<Release> = None;
    let mut current_section: Option<Section> = None;

    for raw_line in markdown.lines() {
        let line = raw_line.trim_end();
        if let Some((version, date)) = parse_release_heading(line) {
            flush_section(&mut current, &mut current_section);
            if let Some(release) = current.take()
                && release.version != "Unreleased"
            {
                releases.push(release);
            }
            current = Some(Release {
                version,
                date,
                sections: Vec::new(),
            });
            continue;
        }

        if current.is_none() {
            continue;
        }

        if let Some(name) = parse_section_heading(line) {
            flush_section(&mut current, &mut current_section);
            current_section = Some(Section {
                title: map_section_title(&name),
                items: Vec::new(),
            });
            continue;
        }

        if is_link_reference_definition(line) {
            continue;
        }

        if let Some(item) = line.strip_prefix("- ") {
            if current_section.is_none() {
                current_section = Some(Section {
                    title: String::new(),
                    items: Vec::new(),
                });
            }
            if let Some(section) = current_section.as_mut() {
                section.items.push(item.trim().to_string());
            }
            continue;
        }

        if is_continuation_line(line)
            && let Some(section) = current_section.as_mut()
            && let Some(last) = section.items.last_mut()
        {
            let cont = line.trim();
            if !cont.is_empty() {
                last.push(' ');
                last.push_str(cont);
            }
        }
    }

    flush_section(&mut current, &mut current_section);
    if let Some(release) = current
        && release.version != "Unreleased"
    {
        releases.push(release);
    }
    releases
}

fn flush_section(current: &mut Option<Release>, section: &mut Option<Section>) {
    if let (Some(release), Some(sec)) = (current.as_mut(), section.take()) {
        // 空標題（無 ### 就出現 bullet）仍保留內容；標題為空字串時略過寫入。
        if sec.title.is_empty() && sec.items.is_empty() {
            return;
        }
        if sec.title.is_empty() {
            return;
        }
        release.sections.push(sec);
    }
}

fn parse_release_heading(line: &str) -> Option<(String, Option<String>)> {
    let rest = line.strip_prefix("## [")?;
    let end = rest.find(']')?;
    let version = rest[..end].trim().to_string();
    if version.is_empty() {
        return None;
    }
    let after = rest[end + 1..].trim();
    let date = after
        .strip_prefix('-')
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_string);
    Some((version, date))
}

fn parse_section_heading(line: &str) -> Option<String> {
    let rest = line.strip_prefix("### ")?;
    let name = rest.trim();
    (!name.is_empty()).then(|| name.to_string())
}

fn is_continuation_line(line: &str) -> bool {
    !line.is_empty()
        && (line.starts_with(' ') || line.starts_with('\t'))
        && !line.trim_start().starts_with('-')
        && !line.trim_start().starts_with('#')
}

/// Keep a Changelog 檔尾的 `[label]: url` 連結定義；即使有縮排也不併入條目。
fn is_link_reference_definition(line: &str) -> bool {
    let trimmed = line.trim_start();
    let Some(rest) = trimmed.strip_prefix('[') else {
        return false;
    };
    let Some(end) = rest.find(']') else {
        return false;
    };
    rest[end + 1..].trim_start().starts_with(':')
}

fn map_section_title(name: &str) -> String {
    match name.trim() {
        "Added" => "新增".into(),
        "Changed" => "變更".into(),
        "Fixed" => "修正".into(),
        "Removed" => "移除".into(),
        "Security" => "安全".into(),
        "Deprecated" => "即將移除".into(),
        other => other.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn releases_are_parsed_without_unreleased() {
        let md = "\
# Changelog\n\
\n\
intro text\n\
\n\
## [Unreleased]\n\
\n\
### Added\n\
\n\
- should skip\n\
\n\
## [0.9.0] - 2026-11-19\n\
\n\
### Added\n\
\n\
- first feature\n\
\n\
## [0.8.1] - 2026-11-16\n\
\n\
### Fixed\n\
\n\
- a bug\n\
";
        let releases = parse_changelog(md);
        assert_eq!(releases.len(), 2);
        assert_eq!(releases[0].version, "0.9.0");
        assert_eq!(releases[0].date.as_deref(), Some("2026-11-19"));
        assert_eq!(releases[1].version, "0.8.1");
        assert!(releases.iter().all(|r| r.version != "Unreleased"));
        assert_eq!(releases[0].sections[0].title, "新增");
        assert_eq!(
            releases[0].sections[0].items,
            vec!["first feature".to_string()]
        );
    }

    #[test]
    fn continuation_lines_join_the_item() {
        let md = "## [1.0.0] - 2026-01-01\n\n### Fixed\n\n- first line\n  continues here\n";
        let releases = parse_changelog(md);
        assert_eq!(releases.len(), 1);
        assert_eq!(
            releases[0].sections[0].items,
            vec!["first line continues here".to_string()]
        );
    }

    #[test]
    fn version_without_date_has_null_date() {
        let md = "## [1.2.3]\n\n### Added\n\n- x\n";
        let releases = parse_changelog(md);
        assert_eq!(releases[0].version, "1.2.3");
        assert_eq!(releases[0].date, None);
    }

    #[test]
    fn unknown_section_title_is_kept() {
        let md = "## [1.0.0] - 2026-01-01\n\n### Custom\n\n- x\n";
        let releases = parse_changelog(md);
        assert_eq!(releases[0].sections[0].title, "Custom");
    }

    #[test]
    fn empty_section_is_kept_with_no_items() {
        let md = "## [1.0.0] - 2026-01-01\n\n### Added\n\n### Fixed\n\n- y\n";
        let releases = parse_changelog(md);
        assert_eq!(releases[0].sections.len(), 2);
        assert_eq!(releases[0].sections[0].title, "新增");
        assert!(releases[0].sections[0].items.is_empty());
        assert_eq!(releases[0].sections[1].items, vec!["y".to_string()]);
    }

    #[test]
    fn embedded_changelog_parses_current_releases() {
        let releases = parse_changelog(EMBEDDED_CHANGELOG);
        assert!(!releases.is_empty());
        assert!(releases.iter().all(|r| r.version != "Unreleased"));
        assert!(releases.iter().any(|r| r.version == "0.9.0"));
        for release in &releases {
            for section in &release.sections {
                for item in &section.items {
                    assert!(
                        !item.contains("https://"),
                        "link reference definitions must not join items: {item}"
                    );
                }
            }
        }
    }

    #[test]
    fn link_reference_definitions_are_ignored() {
        // 單行字串：避免 `\` 續行吃掉縮排空白。
        let md = "## [1.0.0] - 2026-01-01\n### Fixed\n- last item\n[Unreleased]: https://example.test/compare/v1.0.0...main\n[1.0.0]: https://example.test/compare/v0.9.0...v1.0.0\n  [0.9.0]: https://example.test/compare/v0.8.0...v0.9.0\n";
        let releases = parse_changelog(md);
        assert_eq!(releases.len(), 1);
        assert_eq!(releases[0].sections[0].items, vec!["last item".to_string()]);
    }

    #[test]
    fn release_headings_do_not_need_blank_lines() {
        let md = "## [0.9.0] - 2026-11-19\n### Added\n- newer\n## [0.8.1] - 2026-11-16\n### Fixed\n- older\n";
        let releases = parse_changelog(md);
        assert_eq!(releases.len(), 2);
        assert_eq!(releases[0].version, "0.9.0");
        assert_eq!(releases[0].sections[0].items, vec!["newer".to_string()]);
        assert_eq!(releases[1].version, "0.8.1");
        assert_eq!(releases[1].sections[0].items, vec!["older".to_string()]);
    }
}
