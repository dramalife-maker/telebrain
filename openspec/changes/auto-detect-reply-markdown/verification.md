# 驗證紀錄

## 先失敗再實作

- `cargo test --lib send_message_auto_detects_markdown_without_format`：新增測試失敗，`**主要翻譯：**` 實際為 plain、預期 richMessage。
- `cargo test --lib streamed_reply_detects_markdown_without_relay`：新增測試失敗，相同文字實際為 Plain、預期 RichMessage。
- `cargo test --lib chat::format`：邊界測試發現孤立 `*` 被 parser 視為空列表；增加結構內容檢查後完整測試通過。

## 最終檢查

- `cargo test --lib`：778 passed、0 failed、1 ignored（既有 Windows autostart 測試）。
- `cargo fmt --check`：成功。
- `cargo clippy --lib -- -D warnings`：成功。
- `git diff --check`：成功。
- `spectra validate auto-detect-reply-markdown`：成功。
- `spectra analyze auto-detect-reply-markdown --json`：無 Critical 或 Warning，4 項補充範例的 Suggestion。

## 情境覆蓋

| 規格情境 | 測試 |
| --- | --- |
| Omitted format detects Markdown / Ordinary text remains plain | send_message_auto_detects_markdown_without_format |
| Explicit plain preserves Markdown source | send_message_explicit_format_overrides_detection |
| Explicit formats and alias retain their semantics | send_message_explicit_format_overrides_detection、send_message_markdown_format_別名成_rich_message、send_message_不合法_format_回錯誤 |
| Format does not persist across turns | send_message_省略_format_不延續前次_html |
| Streamed Markdown fallback / Streamed plain fallback / Empty streamed fallback | streamed_reply_detects_markdown_without_relay |
| Calling send_message delivers the reply | explicit_plain_relay_overrides_streamed_markdown、rich_message格式時刪除佔位訊息並另發新訊息而非editor |
| Calling send_file delivers a document | 既有 Brain file relay 與 MCP send_file 測試 |

## 審查與限制

明確格式不執行偵測；未知格式仍拒絕；僅解析已收集文字，不存取外部資源；格式選擇紀錄不新增訊息內文。relay 優先、空回覆、附件及錯誤路徑均保留。

尚未重建正式執行檔、重啟服務或實際發送 Telegram 訊息。主規格尚未由 archive 套用，本變更保留在 openspec/changes/auto-detect-reply-markdown。
