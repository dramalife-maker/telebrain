## Context

`MessageFormat::RichMessage` 已透過 raw HTTP 呼叫 `sendRichMessage`，但 `InputRichBlock` 只有 `table`。Telegram Bot API 另提供多種文字／結構 block（含可折疊的 `details` 與 `expandable_blockquote`）以及巢狀 `RichText`。目前 `send_message` 的 text 仍是 JSON 陣列字串，不經 multipart 上傳。

## Goals / Non-Goals

**Goals:**

- 支援本階段所有非媒體 `InputRichBlock` 類型，並能正確 serde 後送出。
- 引入 `RichText`（字串／陣列／typed node），讓段落、標題、引用、表格 cell、details summary 等欄位可帶格式。
- 既有僅含 `table` + 純字串 cell 的 JSON 繼續可反序列化送出。
- 更新 brain briefing 與 MCP／scheduler 說明，列出支援的 block `type` 與最小範例（含折疊區塊）。

**Non-Goals:**

- 媒體 block：`photo`、`video`、`audio`、`document`、`animation`、`voice_note`。
- 會巢狀媒體的 `collage`、`slideshow`。
- draft-only 的 `thinking`／`sendRichMessageDraft`。
- multipart 本機檔上傳、ephemeral rich message、`editMessageText` 的 rich 升級路徑重寫。
- 回傳／入站 `RichBlock*` 解析（只做送出用 Input 型別）。

## Decisions

### 在同一模組擴充 serde 型別，不另起 crate

繼續放在 `src/chat/rich_message.rs`（必要時拆子模組同目錄），沿用既有 `send_rich_message` HTTP 路徑。不升級 teloxide 只為這批 TBA 型別。

### RichText 用 untagged + internally tagged 混合

`RichText` 反序列化接受：

1. JSON string → plain text
2. JSON array → 子節點序列
3. JSON object with `type` → typed node（`bold`、`italic`、`url`、…）

序列化時 plain string 仍輸出為 JSON string，維持既有 table cell 形狀。未知 `type` 的 object 在反序列化時回傳錯誤（不靜默丟棄）。

### InputRichBlock 用 `type` tag（snake_case）對齊官方 type 字串

本階段 variant 與官方 `type` 對照：

| type | 用途 |
|------|------|
| `paragraph` | 段落 |
| `heading` | 標題（`size` 1–6） |
| `pre` | 預格式文字 |
| `footer` | 頁尾 |
| `divider` | 分隔線 |
| `mathematical_expression` | LaTeX 區塊 |
| `anchor` | 錨點 |
| `list` | 清單（含 list item） |
| `blockquote` | 引用（巢狀 blocks） |
| `expandable_blockquote` | 可折疊引用 |
| `pullquote` | 置中引用 |
| `table` | 既有表格（`caption` 升級為 `RichText`） |
| `details` | `<details>` 折疊 |
| `map` | 地圖（`location` + 可選 zoom/width/height/caption） |
| `buttons` | 一列按鈕（`RichMessageButton`） |

巢狀 `blocks` 的 block（`details`、`blockquote`、`list` item）遞迴使用同一 `InputRichBlock` enum；媒體 type 若出現在 JSON 中，反序列化失敗並由既有 `send` 路徑回傳錯誤。

### 先 TDD 鎖定序列化契約再接 briefing

單元測試先覆蓋：各 block 的 `type` 欄位、`details`／`expandable_blockquote` round-trip、RichText 字串／陣列／typed node、舊 table JSON 相容。再更新 briefing／tool description，最後跑既有 richMessage 整合測試。

## Implementation Contract

**Behavior**

- `format=richMessage` 且 `text` 為合法 `InputRichBlock` JSON 陣列時，系統呼叫 `sendRichMessage`，blocks 依序送出。
- 含 `details` 或 `expandable_blockquote` 的陣列可成功序列化並送出。
- 含本階段未支援 type（媒體等）的 JSON 反序列化失敗，呼叫端得到錯誤（不靜默降級成 plain）。

**Interface / data shape**

- `send_message(..., format="richMessage", text=<JSON array>)` 不變。
- 每個 block 必有 `"type": "<official_type>"`。
- `details`：`{"type":"details","summary":<RichText>,"blocks":[...],"is_open":true?}`
- `expandable_blockquote`：`{"type":"expandable_blockquote","text":<RichText>,"credit":<RichText>?}`
- `RichText`：string | array | `{ "type": "...", ... }`
- `table.cells[][].text` 仍可為字串；亦可為完整 RichText。

**Failure modes**

- JSON 非法或未知／未支援 block type → `ChatError`，brain／scheduler 路徑維持既有 warn／錯誤回報行為。
- Telegram API 拒絕（權限、schema）→ 既有 `sendRichMessage 失敗` 錯誤字串。

**Acceptance criteria**

- 單元測試：每個本階段 block type 至少一個序列化斷言；`details` 與 `expandable_blockquote` round-trip；舊 table fixture 仍通過。
- `cargo test` 通過（含既有 richMessage 相關測試）。
- briefing／`send_message` 說明文字列出支援的 type，並含至少一個 `details` 或 `expandable_blockquote` 範例片段。

**Scope boundaries**

- In：上述 block + RichText + 說明文字 + 測試。
- Out：媒體／collage／slideshow／thinking／draft API／multipart 上傳。

## Risks / Trade-offs

- [RichText 型別多、serde 組合複雜] → 以 helper + 分組測試；先覆蓋常用 node（bold/italic/url/code/spoiler），其餘 typed node 用同一 enum 模式一次接齊並各做最小序列化測試。
- [briefing 過長導致 agent 混淆] → 說明只列 type 清單 + 2–3 個最小範例（table、details、paragraph），細節指向「對齊 Bot API InputRichBlock」。
- [map／buttons 仍可能被 API 拒] → 型別與序列化正確即可；執行期拒絕沿用既有錯誤路徑，不在本 change 做權限探測。

