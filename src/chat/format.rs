use pulldown_cmark::{Event, Options, Parser, Tag};

use super::MessageFormat;

impl MessageFormat {
    /// 未指定格式的文字含 Markdown 結構時選 RichMessage。
    pub fn detect(text: &str) -> Self {
        let options = Options::ENABLE_TABLES | Options::ENABLE_STRIKETHROUGH;
        let mut stack = Vec::new();
        let mut formatting_depth = 0usize;
        let has_markdown = Parser::new_ext(text, options).any(|event| match event {
            Event::Start(tag) => {
                if matches!(tag, Tag::Link { .. } | Tag::Image { .. }) {
                    return true;
                }
                let formatting = matches!(
                    tag,
                    Tag::Emphasis
                        | Tag::Strong
                        | Tag::Heading { .. }
                        | Tag::List(_)
                        | Tag::BlockQuote(_)
                        | Tag::CodeBlock(_)
                        | Tag::Table(_)
                        | Tag::Strikethrough
                );
                stack.push(formatting);
                formatting_depth += usize::from(formatting);
                false
            }
            Event::End(_) => {
                formatting_depth -= usize::from(stack.pop().unwrap_or(false));
                false
            }
            Event::Code(code) => !code.trim().is_empty(),
            Event::Text(text) => formatting_depth > 0 && !text.trim().is_empty(),
            _ => false,
        });
        if has_markdown {
            Self::RichMessage
        } else {
            Self::Plain
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn detects_markdown_structures() {
        for text in [
            "**主要翻譯：**",
            "*斜體*",
            "# 晨報",
            "[連結](https://example.com)",
            "![圖片](https://example.com/a.png)",
            "- 第一項\n- 第二項",
            "1. 項目",
            "> 引用",
            "`code`",
            "```rust\nlet x = 1;\n```",
            "    code",
            "| a | b |\n| --- | --- |\n| 1 | 2 |",
            "~~刪除~~",
        ] {
            assert_eq!(
                MessageFormat::detect(text),
                MessageFormat::RichMessage,
                "{text}"
            );
        }
    }

    #[test]
    fn ordinary_text_and_literal_markers_remain_plain() {
        for text in [
            "",
            "hello",
            "一般段落\n\n下一段",
            "wallet_url and 2 * 3",
            "*",
            "_",
            "#",
            ">",
            "1.",
            "hello\n\n*",
            "**未閉合",
            r"\*\*原始文字\*\*",
            "<b>HTML</b>",
            "---",
            "https://example.com",
            "name_with_underscores",
        ] {
            assert_eq!(MessageFormat::detect(text), MessageFormat::Plain, "{text}");
        }
    }
}
