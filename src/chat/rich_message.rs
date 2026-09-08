//! Telegram Bot API 10.1+ Rich Messages（`sendRichMessage`）。
//!
//! teloxide-core 0.13.0 只到 TBA 8.3，沒有這批型別，因此繞過 teloxide，
//! 直接用 reqwest 打 raw HTTP API（沿用 `telegram::telegram_method_url`）。
//!
//! 本階段涵蓋非媒體 `InputRichBlock` 與巢狀 `RichText`；欄位對照
//! <https://core.telegram.org/bots/api#sendrichmessage> /
//! <https://core.telegram.org/bots/api#inputrichblock>。

use serde::{Deserialize, Serialize};

use super::ChatError;
use super::telegram::telegram_method_url;

fn default_align() -> String {
    "left".into()
}

fn default_valign() -> String {
    "middle".into()
}

/// Telegram `RichText`：純字串、巢狀節點陣列，或帶 `type` 的格式化節點。
///
/// 反序列化依序嘗試 string → array → typed object；未知 `type` 的 object
/// 三種都不匹配，回傳錯誤（不靜默丟棄）。
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(untagged)]
pub enum RichText {
    Plain(String),
    Array(Vec<RichText>),
    Node(Box<RichTextNode>),
}

impl From<&str> for RichText {
    fn from(s: &str) -> Self {
        RichText::Plain(s.to_string())
    }
}

impl From<String> for RichText {
    fn from(s: String) -> Self {
        RichText::Plain(s)
    }
}

/// `RichText` 的格式化節點（不含需完整 `User` 的 `text_mention`）。
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum RichTextNode {
    Bold {
        text: Box<RichText>,
    },
    Italic {
        text: Box<RichText>,
    },
    Underline {
        text: Box<RichText>,
    },
    Strikethrough {
        text: Box<RichText>,
    },
    Spoiler {
        text: Box<RichText>,
    },
    Subscript {
        text: Box<RichText>,
    },
    Superscript {
        text: Box<RichText>,
    },
    Marked {
        text: Box<RichText>,
    },
    Code {
        text: Box<RichText>,
    },
    Url {
        text: Box<RichText>,
        url: String,
    },
    EmailAddress {
        text: Box<RichText>,
        email_address: String,
    },
    PhoneNumber {
        text: Box<RichText>,
        phone_number: String,
    },
    BankCardNumber {
        text: Box<RichText>,
        bank_card_number: String,
    },
    Mention {
        text: Box<RichText>,
        username: String,
    },
    Hashtag {
        text: Box<RichText>,
        hashtag: String,
    },
    Cashtag {
        text: Box<RichText>,
        cashtag: String,
    },
    BotCommand {
        text: Box<RichText>,
        bot_command: String,
    },
    CustomEmoji {
        custom_emoji_id: String,
        alternative_text: String,
    },
    MathematicalExpression {
        expression: String,
    },
    DateTime {
        text: Box<RichText>,
        unix_time: i64,
        date_time_format: String,
    },
    Anchor {
        name: String,
    },
    AnchorLink {
        text: Box<RichText>,
        anchor_name: String,
    },
    Reference {
        text: Box<RichText>,
        name: String,
    },
    ReferenceLink {
        text: Box<RichText>,
        reference_name: String,
    },
    Button {
        button: RichMessageButton,
    },
}

/// 區塊 caption（`RichBlockCaption`）。
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct RichBlockCaption {
    pub text: RichText,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub credit: Option<RichText>,
}

/// 表格中的一個儲存格（`RichBlockTableCell`）。
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RichTableCell {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub text: Option<RichText>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub is_header: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub colspan: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rowspan: Option<u32>,
    /// `left` / `center` / `right`；省略時預設 `left`。
    #[serde(default = "default_align")]
    pub align: String,
    /// `top` / `middle` / `bottom`；省略時預設 `middle`。
    #[serde(default = "default_valign")]
    pub valign: String,
}

/// 送出用的表格 block（`InputRichBlockTable`）。
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockTable {
    /// Telegram 官方欄位名是 `cells`；`rows` 為舊別名，反序列化時仍接受。
    #[serde(alias = "rows")]
    pub cells: Vec<Vec<RichTableCell>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub caption: Option<RichText>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub is_bordered: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub is_striped: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub is_compact: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockParagraph {
    pub text: RichText,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockHeading {
    pub text: RichText,
    /// 1–6。
    pub size: u8,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockPre {
    pub text: RichText,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub language: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockFooter {
    pub text: RichText,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockDivider {}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockMathematicalExpression {
    pub expression: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockAnchor {
    pub name: String,
}

/// 清單項目（`InputRichBlockListItem`）。
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockListItem {
    pub blocks: Vec<InputRichBlock>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub has_checkbox: bool,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub is_checked: bool,
    /// 有序列表的項目數值標籤。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub value: Option<i64>,
    /// 有序列表標籤型別：`a`／`A`／`i`／`I`／`1`。
    #[serde(default, rename = "type", skip_serializing_if = "Option::is_none")]
    pub label_type: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockList {
    pub items: Vec<InputRichBlockListItem>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockBlockquote {
    pub blocks: Vec<InputRichBlock>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub credit: Option<RichText>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockExpandableBlockquote {
    pub text: RichText,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub credit: Option<RichText>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockPullquote {
    pub text: RichText,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub credit: Option<RichText>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockDetails {
    pub summary: RichText,
    pub blocks: Vec<InputRichBlock>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub is_open: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RichBlockMapLocation {
    pub latitude: f64,
    pub longitude: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockMap {
    pub location: RichBlockMapLocation,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub zoom: Option<u32>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub width: Option<u32>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub height: Option<u32>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub caption: Option<RichBlockCaption>,
}

/// Rich message 列內按鈕（`RichMessageButton`）；本階段支援 url／callback／style。
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct RichMessageButton {
    pub text: RichText,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub style: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub callback_data: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct InputRichBlockButtons {
    pub buttons: Vec<RichMessageButton>,
    /// `left`／`center`／`right`。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub align: Option<String>,
}

/// Rich message 的組成 block；媒體類型（`photo`／`video`／…）與
/// `collage`／`slideshow`／`thinking` 不在此 enum 中，反序列化時失敗。
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(tag = "type", rename_all = "snake_case")]
pub enum InputRichBlock {
    Paragraph(InputRichBlockParagraph),
    Heading(InputRichBlockHeading),
    Pre(InputRichBlockPre),
    Footer(InputRichBlockFooter),
    Divider(InputRichBlockDivider),
    MathematicalExpression(InputRichBlockMathematicalExpression),
    Anchor(InputRichBlockAnchor),
    List(InputRichBlockList),
    Blockquote(InputRichBlockBlockquote),
    ExpandableBlockquote(InputRichBlockExpandableBlockquote),
    Pullquote(InputRichBlockPullquote),
    Table(InputRichBlockTable),
    Details(InputRichBlockDetails),
    Map(InputRichBlockMap),
    Buttons(InputRichBlockButtons),
}

/// `sendRichMessage` 的內容：恰好一個 `blocks` 或 `markdown` 欄位。
#[derive(Debug, Clone)]
pub enum RichMessageContent {
    Blocks(Vec<InputRichBlock>),
    /// Telegram Rich Markdown（非 MarkdownV2）。
    Markdown(String),
}

/// `format=richMessage` 偵測：`text.trim_start()` 以 `[` 開頭 → 嘗試 blocks；
/// 反序列化失敗則改送原始 text 為 `rich_message.markdown`。
pub fn resolve_rich_message_content(text: &str) -> Result<RichMessageContent, ChatError> {
    if text.trim_start().starts_with('[') {
        match serde_json::from_str::<Vec<InputRichBlock>>(text) {
            Ok(blocks) => Ok(RichMessageContent::Blocks(blocks)),
            Err(err) => {
                tracing::warn!(%err, "richMessage blocks 解析失敗，改送 markdown");
                Ok(RichMessageContent::Markdown(text.to_string()))
            }
        }
    } else {
        Ok(RichMessageContent::Markdown(text.to_string()))
    }
}

/// `InputRichMessage` 物件：恰好含 `blocks` 或 `markdown`。
pub fn rich_message_object(content: &RichMessageContent) -> serde_json::Value {
    match content {
        RichMessageContent::Blocks(blocks) => serde_json::json!({ "blocks": blocks }),
        RichMessageContent::Markdown(markdown) => serde_json::json!({ "markdown": markdown }),
    }
}

/// 打 `sendRichMessage`，回傳新訊息的 message_id。
pub async fn send_rich_message(
    client: &reqwest::Client,
    api_url: reqwest::Url,
    token: &str,
    chat_id: i64,
    thread_id: Option<i32>,
    reply_to_message_id: Option<i32>,
    content: RichMessageContent,
) -> Result<String, ChatError> {
    let url = telegram_method_url(api_url, token, "sendRichMessage");

    let mut body = serde_json::json!({
        "chat_id": chat_id,
        "rich_message": rich_message_object(&content),
    });
    if let Some(tid) = thread_id {
        body["message_thread_id"] = serde_json::json!(tid);
    }
    if let Some(rid) = reply_to_message_id {
        body["reply_parameters"] = serde_json::json!({ "message_id": rid });
    }

    let http_resp = client
        .post(url)
        .json(&body)
        .send()
        .await
        .map_err(|e| ChatError::Other(e.into()))?;
    let status = http_resp.status();
    let resp: serde_json::Value = http_resp
        .json()
        .await
        .map_err(|e| ChatError::Other(e.into()))?;

    if !status.is_success() || resp.get("ok").and_then(|v| v.as_bool()) != Some(true) {
        let description = resp
            .get("description")
            .and_then(|v| v.as_str())
            .unwrap_or("(無 description 欄位)");
        return Err(ChatError::Other(anyhow::anyhow!(
            "sendRichMessage 失敗 status={status} description={description}"
        )));
    }

    resp.get("result")
        .and_then(|r| r.get("message_id"))
        .and_then(|v| v.as_i64())
        .map(|id| id.to_string())
        .ok_or_else(|| ChatError::Other(anyhow::anyhow!("sendRichMessage 回應缺少 message_id")))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn table_block_序列化為_type_table_與_cells() {
        let block = InputRichBlock::Table(InputRichBlockTable {
            cells: vec![vec![RichTableCell {
                text: Some(RichText::Plain("a".to_string())),
                is_header: false,
                colspan: None,
                rowspan: None,
                align: "left".to_string(),
                valign: "middle".to_string(),
            }]],
            caption: None,
            is_bordered: true,
            is_striped: false,
            is_compact: false,
        });
        let json = serde_json::to_value(&block).unwrap();
        assert_eq!(json["type"], "table");
        assert_eq!(json["cells"][0][0]["text"], "a");
        assert_eq!(json["cells"][0][0]["align"], "left");
        assert_eq!(json["cells"][0][0]["valign"], "middle");
        assert_eq!(json["is_bordered"], true);
        assert!(json.get("is_striped").is_none());
        assert!(json.get("rows").is_none());
    }

    #[test]
    fn send_body_包在_rich_message_內() {
        let blocks = vec![InputRichBlock::Table(InputRichBlockTable {
            cells: vec![vec![RichTableCell {
                text: Some(RichText::from("x")),
                is_header: true,
                colspan: None,
                rowspan: None,
                align: "center".into(),
                valign: "top".into(),
            }]],
            caption: Some("cap".into()),
            is_bordered: false,
            is_striped: false,
            is_compact: true,
        })];
        let body = serde_json::json!({
            "chat_id": 1,
            "rich_message": { "blocks": blocks },
        });
        assert!(body.get("blocks").is_none());
        assert_eq!(body["rich_message"]["blocks"][0]["type"], "table");
        assert_eq!(
            body["rich_message"]["blocks"][0]["cells"][0][0]["is_header"],
            true
        );
        assert_eq!(body["rich_message"]["blocks"][0]["is_compact"], true);
    }

    #[test]
    fn 反序列化接受舊欄位名_rows_並補預設_align_valign() {
        let blocks: Vec<InputRichBlock> = serde_json::from_str(
            r#"[{"type":"table","rows":[[{"text":"a"}]],"is_bordered":true}]"#,
        )
        .unwrap();
        match &blocks[0] {
            InputRichBlock::Table(t) => {
                assert_eq!(t.cells[0][0].text, Some(RichText::Plain("a".to_string())));
                assert_eq!(t.cells[0][0].align, "left");
                assert_eq!(t.cells[0][0].valign, "middle");
                assert!(t.is_bordered);
            }
            other => panic!("expected table block, got {other:?}"),
        }
        let out = serde_json::to_value(&blocks[0]).unwrap();
        assert!(out.get("cells").is_some());
        assert!(out.get("rows").is_none());
    }

    #[test]
    fn richtext_plain_string_round_trips_as_string() {
        let block = InputRichBlock::Paragraph(InputRichBlockParagraph {
            text: RichText::Plain("hello".to_string()),
        });
        let json = serde_json::to_value(&block).unwrap();
        assert_eq!(json["text"], "hello");

        let back: InputRichBlock =
            serde_json::from_value(serde_json::json!({"type": "paragraph", "text": "hello"}))
                .unwrap();
        match back {
            InputRichBlock::Paragraph(p) => {
                assert_eq!(p.text, RichText::Plain("hello".to_string()))
            }
            _ => panic!("expected paragraph"),
        }
    }

    #[test]
    fn richtext_typed_bold_serializes_and_deserializes() {
        let text: RichText = serde_json::from_value(serde_json::json!({
            "type": "bold",
            "text": "hi"
        }))
        .unwrap();
        match &text {
            RichText::Node(node) => match node.as_ref() {
                RichTextNode::Bold { text } => {
                    assert_eq!(**text, RichText::Plain("hi".to_string()));
                }
                other => panic!("expected bold node, got {other:?}"),
            },
            other => panic!("expected typed node, got {other:?}"),
        }

        let json = serde_json::to_value(&text).unwrap();
        assert_eq!(json["type"], "bold");
        assert_eq!(json["text"], "hi");
    }

    #[test]
    fn richtext_array_node_round_trips() {
        let text: RichText = serde_json::from_value(serde_json::json!([
            "a",
            {"type": "italic", "text": "b"}
        ]))
        .unwrap();
        match &text {
            RichText::Array(nodes) => {
                assert_eq!(nodes.len(), 2);
                assert_eq!(nodes[0], RichText::Plain("a".to_string()));
            }
            other => panic!("expected array, got {other:?}"),
        }
        let json = serde_json::to_value(&text).unwrap();
        assert!(json.is_array());
        assert_eq!(json[0], "a");
        assert_eq!(json[1]["type"], "italic");
    }

    #[test]
    fn details_block_serializes_with_summary_and_nested_blocks() {
        let block = InputRichBlock::Details(InputRichBlockDetails {
            summary: RichText::Plain("More".to_string()),
            blocks: vec![InputRichBlock::Paragraph(InputRichBlockParagraph {
                text: RichText::Plain("Hidden".to_string()),
            })],
            is_open: false,
        });
        let json = serde_json::to_value(&block).unwrap();
        assert_eq!(json["type"], "details");
        assert_eq!(json["summary"], "More");
        assert_eq!(json["blocks"][0]["type"], "paragraph");
        assert_eq!(json["blocks"][0]["text"], "Hidden");
        assert!(json.get("is_open").is_none());
    }

    #[test]
    fn expandable_blockquote_block_serializes() {
        let block = InputRichBlock::ExpandableBlockquote(InputRichBlockExpandableBlockquote {
            text: RichText::Plain("Long quote".to_string()),
            credit: None,
        });
        let json = serde_json::to_value(&block).unwrap();
        assert_eq!(json["type"], "expandable_blockquote");
        assert_eq!(json["text"], "Long quote");
    }

    #[test]
    fn heading_and_list_and_divider_blocks_serialize_with_type_tag() {
        let heading = InputRichBlock::Heading(InputRichBlockHeading {
            text: RichText::Plain("Title".to_string()),
            size: 2,
        });
        assert_eq!(serde_json::to_value(&heading).unwrap()["type"], "heading");

        let list = InputRichBlock::List(InputRichBlockList {
            items: vec![InputRichBlockListItem {
                blocks: vec![InputRichBlock::Paragraph(InputRichBlockParagraph {
                    text: RichText::Plain("item".to_string()),
                })],
                has_checkbox: false,
                is_checked: false,
                value: Some(1),
                label_type: Some("1".into()),
            }],
        });
        let list_json = serde_json::to_value(&list).unwrap();
        assert_eq!(list_json["type"], "list");
        assert!(list_json.get("is_ordered").is_none());
        assert_eq!(list_json["items"][0]["type"], "1");
        assert_eq!(list_json["items"][0]["value"], 1);

        let divider = InputRichBlock::Divider(InputRichBlockDivider {});
        assert_eq!(serde_json::to_value(&divider).unwrap()["type"], "divider");
    }

    #[test]
    fn remaining_structure_blocks_serialize_with_type_tag() {
        let pre = InputRichBlock::Pre(InputRichBlockPre {
            text: RichText::from("code"),
            language: Some("rust".into()),
        });
        assert_eq!(serde_json::to_value(&pre).unwrap()["type"], "pre");

        let footer = InputRichBlock::Footer(InputRichBlockFooter {
            text: RichText::from("ft"),
        });
        assert_eq!(serde_json::to_value(&footer).unwrap()["type"], "footer");

        let math = InputRichBlock::MathematicalExpression(InputRichBlockMathematicalExpression {
            expression: "x^2".into(),
        });
        assert_eq!(
            serde_json::to_value(&math).unwrap()["type"],
            "mathematical_expression"
        );

        let anchor = InputRichBlock::Anchor(InputRichBlockAnchor { name: "top".into() });
        assert_eq!(serde_json::to_value(&anchor).unwrap()["type"], "anchor");

        let bq = InputRichBlock::Blockquote(InputRichBlockBlockquote {
            blocks: vec![InputRichBlock::Paragraph(InputRichBlockParagraph {
                text: RichText::from("q"),
            })],
            credit: None,
        });
        assert_eq!(serde_json::to_value(&bq).unwrap()["type"], "blockquote");

        let pq = InputRichBlock::Pullquote(InputRichBlockPullquote {
            text: RichText::from("pull"),
            credit: None,
        });
        assert_eq!(serde_json::to_value(&pq).unwrap()["type"], "pullquote");

        let map = InputRichBlock::Map(InputRichBlockMap {
            location: RichBlockMapLocation {
                latitude: 1.0,
                longitude: 2.0,
            },
            zoom: Some(10),
            width: None,
            height: None,
            caption: Some(RichBlockCaption {
                text: RichText::from("here"),
                credit: None,
            }),
        });
        let map_json = serde_json::to_value(&map).unwrap();
        assert_eq!(map_json["type"], "map");
        assert_eq!(map_json["caption"]["text"], "here");

        let buttons = InputRichBlock::Buttons(InputRichBlockButtons {
            buttons: vec![RichMessageButton {
                text: RichText::from("Go"),
                style: Some("primary".into()),
                url: Some("https://example.com".into()),
                callback_data: None,
            }],
            align: Some("center".into()),
        });
        let btn_json = serde_json::to_value(&buttons).unwrap();
        assert_eq!(btn_json["type"], "buttons");
        assert_eq!(btn_json["align"], "center");
        assert_eq!(btn_json["buttons"][0]["url"], "https://example.com");
    }

    #[test]
    fn list_item_and_buttons_deserialize_official_fields() {
        let blocks: Vec<InputRichBlock> = serde_json::from_str(
            r#"[{
                "type":"list",
                "items":[{
                    "blocks":[{"type":"paragraph","text":"a"}],
                    "has_checkbox":true,
                    "is_checked":true,
                    "value":2,
                    "type":"a"
                }]
            },{
                "type":"buttons",
                "align":"left",
                "buttons":[{"text":"ok","callback_data":"cb1"}]
            },{
                "type":"map",
                "location":{"latitude":0.0,"longitude":0.0},
                "caption":{"text":"c","credit":"cite"}
            }]"#,
        )
        .unwrap();
        match &blocks[0] {
            InputRichBlock::List(list) => {
                assert!(list.items[0].has_checkbox);
                assert!(list.items[0].is_checked);
                assert_eq!(list.items[0].value, Some(2));
                assert_eq!(list.items[0].label_type.as_deref(), Some("a"));
            }
            other => panic!("expected list, got {other:?}"),
        }
        match &blocks[1] {
            InputRichBlock::Buttons(b) => {
                assert_eq!(b.align.as_deref(), Some("left"));
                assert_eq!(b.buttons[0].callback_data.as_deref(), Some("cb1"));
            }
            other => panic!("expected buttons, got {other:?}"),
        }
        match &blocks[2] {
            InputRichBlock::Map(m) => {
                let cap = m.caption.as_ref().expect("caption");
                assert_eq!(cap.text, RichText::Plain("c".into()));
                assert_eq!(cap.credit, Some(RichText::Plain("cite".into())));
            }
            other => panic!("expected map, got {other:?}"),
        }
    }

    #[test]
    fn unsupported_media_block_type_fails_deserialization() {
        let result: Result<Vec<InputRichBlock>, _> =
            serde_json::from_str(r#"[{"type":"photo","media":"tg://photo?id=1"}]"#);
        assert!(result.is_err());
    }

    #[test]
    fn unknown_list_is_ordered_field_is_ignored_on_deserialize() {
        // 舊／錯誤 payload 若帶 is_ordered，不得當成有序列表語意；官方靠 item.type/value。
        let blocks: Vec<InputRichBlock> = serde_json::from_str(
            r#"[{"type":"list","is_ordered":true,"items":[{"blocks":[{"type":"paragraph","text":"x"}]}]}]"#,
        )
        .unwrap();
        let json = serde_json::to_value(&blocks[0]).unwrap();
        assert!(json.get("is_ordered").is_none());
    }

    #[test]
    fn rich_markdown_string_uses_markdown_field_without_blocks() {
        // trim 後非 `[` → Rich Markdown；markdown 欄位用原始 text（含前導空白）。
        let text = "  # Title\n\n| a | b |\n| - | - |\n| 1 | 2 |";
        let content = resolve_rich_message_content(text).expect("markdown path");
        match &content {
            RichMessageContent::Markdown(s) => assert_eq!(s, text),
            other => panic!("expected Markdown, got {other:?}"),
        }
        let body = serde_json::json!({
            "chat_id": 1,
            "rich_message": rich_message_object(&content),
        });
        assert_eq!(body["rich_message"]["markdown"], text);
        assert!(body["rich_message"].get("blocks").is_none());
    }

    #[test]
    fn invalid_json_array_falls_back_to_markdown() {
        let text = "[{not-valid-json";
        let content = resolve_rich_message_content(text).expect("fallback");
        match &content {
            RichMessageContent::Markdown(s) => assert_eq!(s, text),
            other => panic!("expected Markdown fallback, got {other:?}"),
        }
        let body = serde_json::json!({
            "chat_id": 1,
            "rich_message": rich_message_object(&content),
        });
        assert_eq!(body["rich_message"]["markdown"], text);
        assert!(body["rich_message"].get("blocks").is_none());
    }

    #[test]
    fn invalid_block_on_bracket_prefix_falls_back_to_markdown() {
        let text = r#"[{"type":"photo","media":"tg://photo?id=1"}]"#;
        let content = resolve_rich_message_content(text).expect("fallback");
        match content {
            RichMessageContent::Markdown(s) => assert_eq!(s, text),
            other => panic!("expected Markdown fallback, got {other:?}"),
        }
    }

    #[test]
    fn missing_nested_blocks_field_falls_back_to_markdown() {
        // list item 缺 blocks 時不得硬失敗。
        let text = r#"[{"type":"list","items":[{"text":"壞的 item"}]}]"#;
        let content = resolve_rich_message_content(text).expect("fallback");
        match content {
            RichMessageContent::Markdown(s) => assert_eq!(s, text),
            other => panic!("expected Markdown fallback, got {other:?}"),
        }
    }

    #[test]
    fn valid_blocks_json_uses_blocks_field_not_markdown() {
        let text = r#"[{"type":"details","summary":"More","blocks":[{"type":"paragraph","text":"Hidden"}]}]"#;
        let content = resolve_rich_message_content(text).expect("blocks path");
        match &content {
            RichMessageContent::Blocks(blocks) => {
                assert!(matches!(blocks[0], InputRichBlock::Details(_)));
            }
            other => panic!("expected Blocks, got {other:?}"),
        }
        let body = serde_json::json!({
            "chat_id": 1,
            "rich_message": rich_message_object(&content),
        });
        assert_eq!(body["rich_message"]["blocks"][0]["type"], "details");
        assert!(body["rich_message"].get("markdown").is_none());
    }

    #[test]
    fn leading_whitespace_then_bracket_still_selects_blocks() {
        let text = "\n  [{\"type\":\"table\",\"cells\":[[{\"text\":\"a\",\"is_header\":true}]]}]";
        let content = resolve_rich_message_content(text).expect("blocks after trim");
        match content {
            RichMessageContent::Blocks(blocks) => {
                assert!(matches!(blocks[0], InputRichBlock::Table(_)));
            }
            other => panic!("expected Blocks, got {other:?}"),
        }
    }
}
