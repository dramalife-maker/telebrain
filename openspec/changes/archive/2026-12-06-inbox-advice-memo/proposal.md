## Why

同事常 @ 擁有者同步資訊（部署時間、環境網址、人事異動），這類訊息不是待辦，現行分析多半判為 skip 或硬塞成待辦。擁有者 2026-12-05 決定（grill-me Q6–Q12、原型 `dist/proto/memo.html` 選 A 常駐草稿卡＋R1 相關區塊）：分析時區分「待辦／知會」，並草擬一份記憶草稿；卡片上「記下來」經擁有者確認才寫入長期記憶；卡片詳情列出相關記憶與卡片。依賴 `memory-index-on-demand`（記憶的標題、標籤、有效期、來源欄位與相似演算法）。

## What Changes

- 分析結果新增 `kind`（`action`／`fyi`）與選填 `memo`（`title`、`content`、`tag`、`expires_at`）。`fyi` 必須有 memo，不要求問題或回覆草稿，`next_step` 可空。分析提示加入「同步給擁有者、不需回應的資訊 → suggest＋fyi」。舊建議視為 `action`。
- memo 沒給 `tag` 時，系統帶入來源話題名，沒有話題名就用來源聊天名（截 30 字）。
- 控制台建議詳情：
  - 標題列與清單標出「知會」。
  - 卡片上常駐「記憶草稿」區（標題、內容、標籤、有效期、相似記憶的「新增／取代 #id」選項），可就地編輯。
  - 知會卡的主按鈕是「記下來」，待辦卡的「記下來」是次要按鈕。沒有草稿時，按「記下來」會用摘要預填。
  - 主欄底部有「相關」區（最多 3 筆記憶＋3 張卡片，附原因）。
- `POST /api/inbox/advice/{id}/memo`：以擁有者確認後的欄位寫入**全域**記憶（`source_advice_id` 指向此建議），或依 `replace_id` 更新既有記憶。
  - 知會卡記下後，同時略過卡片（可用提示上的「復原」恢復卡片，記憶不刪）。
  - 待辦卡狀態不動。
- `GET /api/inbox/advice/{id}/related`：相關記憶與相關卡片。
- 判斷錯誤時三種改法：加入待辦即自動轉待辦卡；點「知會／待辦」標籤手動切換（`POST /api/inbox/advice/{id}/kind`）；討論助手用 `inbox_advice_propose` 的 `kind` 提議、擁有者採用。
- 建議討論的助手可用 `inbox_advice_propose` 提議修改 memo（走現有「提議的更新」採用流程），討論 session 不提供 `memory_add`／`memory_update`／`memory_remove`。
- Telegram 建議通知對知會卡加「知會」字樣，按鈕不變；Telegram 不提供「記下來」。

## Non-Goals

- Telegram 上的「記下來」、memo 預覽。
- 手動連結、取代歷史、向量搜尋。
- 回填舊建議的 kind／memo。
- 改建議資料表結構（kind、memo 存在 result_json；「已記下」由 `memories.source_advice_id` 反查）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：「Structured suggestions from isolated analysis」加入 kind、memo 與 fyi 規則；新增「Telegram notification labels informational Advice」。
- `inbox-http-api`：新增「Save an Advice memo to long-term memory」「Advice kind can be changed」「Related memories and Advice」。
- `inbox-console`：新增「Advice memo draft and save」「Related section in Advice detail」「Informational Advice label」。
- `inbox-advice-thread`：新增「Brain proposes memo changes」「Brain proposes a kind change」「Discussion sessions cannot write memories」。

## Impact

- Affected specs: inbox-proactive-advice, inbox-http-api, inbox-console, inbox-advice-thread
- Affected code: domain/inbox/advice_analysis.go, domain/inbox/advice_proposal.go, domain/inbox/advice_format.go, application/inbox（command／query）, services/inbox, services/mcp/advice_tools.go, services/mcp/server.go, services/brain（討論 session 的 MCP 工具範圍）, controllers/inbox, views/js/inbox/detail.js, views/js/inbox/list.js, views/css/pages.css, scripts/test-views.cjs, contract-tests, AGENTS.md, CHANGELOG.md
