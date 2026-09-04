## Context

`sendRichMessage` 的 `InputRichMessage` 支援三選一：`blocks`、`markdown`、`html`。telebrain 目前只實作 `blocks`，且 `format=richMessage` 強制把 `text` 當 JSON 陣列解析。Agent 產巢狀 JSON 成本高；Rich Markdown（GFM 風格）可表達標題、清單、表格、details 等。既有 `format=markdown` 仍走 `sendMessage` + MarkdownV2，與 Rich Markdown 方言不同。

## Goals / Non-Goals

**Goals:**

- `format=richMessage` 自動偵測：trim 後以 `[` 開頭 → `blocks`；否則 → `markdown` 欄位
- 以 `[` 開頭但反序列化失敗 → 硬失敗（不 fallback 成 markdown）
- 更新 agent 可見文件（briefing／tool desc／scheduler prompt）
- 既有合法 blocks JSON 行為不變

**Non-Goals:**

- 不新增 `richMarkdown`／`richHtml` format
- 不實作 `InputRichMessage.html` 自動路徑
- 不支援 rich message `media`／媒體 block
- 不改送出失敗後的 Plain 降級策略（排程有、主對話 brain 無，維持現況）
- 不改 `format=markdown`／`html` 的 `sendMessage` parse_mode 行為

## Decisions

### 偵測規則：trim 後 prefix `[` 決定路徑

- **選擇**：`text.trim_start()`（或等效 trim）後第一個字元為 `[` → blocks；否則 → markdown。
- **替代**：先嘗試整段 JSON parse 再 fallback — 拒絕，因為半殘 JSON 可能被當 markdown 送出。
- **替代**：新 format 名稱 — 拒絕，agent 負擔較大。

### 硬失敗邊界

- 以 `[` 開頭時：JSON 非陣列、或陣列元素無法反序列化為支援的 `InputRichBlock` → 回傳錯誤，不呼叫 `sendRichMessage`，也不改寫成 markdown。
- 送出失敗後的 Plain 降級：沿用既有呼叫端行為，本次不改。

### API 形狀：擴充 `send_rich_message` 內容參數

- **選擇**：`send_rich_message`（或同等入口）接受 enum／雙路徑：`Blocks(Vec<InputRichBlock>)` 或 `Markdown(String)`，序列化為 `rich_message.blocks` 或 `rich_message.markdown`。
- Telegram `ChatAdapter.send` 在 `MessageFormat::RichMessage` 分支依偵測規則分流後呼叫該入口。
- `MessageFormat::RichMessage` 語意改為「`text` 為 Rich Markdown 字串或 InputRichBlock JSON 陣列」。

### Agent 文件只引導 Rich Markdown

- Briefing／`send_message` tool description／scheduler prompt：只教 `format=richMessage` + Telegram Rich Markdown（標題、表格、`<details>`）；不提 JSON blocks。
- 不在 agent 可見文件列出 block type／cells／size／list.blocks schema。
- Runtime 仍保留 `[` → blocks 偵測與硬失敗（程式路徑不變，只是文件不推）。
- 明確區分：`format=markdown` = MarkdownV2／一般訊息；`format=richMessage` = Rich Markdown／`sendRichMessage`。

## Implementation Contract

**Behavior**

- `ChatAdapter.send(..., format=RichMessage, text=T)`：
  - `T` trim 後以 `[` 開頭 → 解析為 `Vec<InputRichBlock>`，`sendRichMessage` 的 `rich_message` 含 `blocks`
  - 否則 → `rich_message` 含 `markdown` 字串（內容為原始或 trim 後的文字；實作須固定一種並在測試鎖定）
  - 以 `[` 開頭但解析失敗 → `Err`，不送出
- `format=markdown` 仍只走 `sendMessage` + MarkdownV2

**Interface / data shape**

- MCP：`send_message(format="richMessage", text=...)` allowlist 不變
- HTTP body：`{ "chat_id", "rich_message": { "blocks": [...] } }` 或 `{ "chat_id", "rich_message": { "markdown": "..." } }`（恰好一個內容欄位）

**Failure modes**

- Blocks 路徑反序列化失敗：錯誤回傳給呼叫端（與現有 JSON 錯誤同類）
- Telegram API 失敗：brain 僅 warn；scheduler 既有 Plain 降級不變

**Acceptance criteria**

- 單元測試：markdown 字串 body 含 `rich_message.markdown`、無 `blocks`；合法 blocks JSON 仍含 `blocks`；以 `[` 開頭的非法 JSON 失敗且不產生 markdown body
- Briefing／tool desc／scheduler prompt 斷言含 Rich Markdown 與 foldable（`<details>`／details），且不含 JSON blocks schema 範例（`"type":"table"`／cells 等）
- `cargo test` 相關測試通過

**Scope boundaries**

- In：偵測、`send_rich_message` markdown 路徑、文件、測試
- Out：html 欄位、media、brain Plain 降級、新 format 名稱

## Risks / Trade-offs

- [Risk] 合法 Rich Markdown 恰好以 `[` 開頭（例如連結參考）→ 被誤判為 blocks 並硬失敗 → Mitigation：agent 文件引導避免以 `[` 開頭；必要時包一層段落；後續若回報再評估更嚴的偵測
- [Risk] Agent 混淆 MarkdownV2 與 Rich Markdown → Mitigation：briefing／tool／scheduler 明確對照兩種 format
- [Trade-off] 不開 html 自動路徑 → 需 HTML-only 標籤時仍靠 markdown 內嵌 HTML（API 允許）或改用 blocks（runtime 仍支援，文件不推）
- [Trade-off] Agent 文件不教 blocks → 進階 JSON 結構需查 Bot API 或之後再開文件
