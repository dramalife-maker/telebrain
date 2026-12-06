## Context

- 分析結果 `AdviceAnalysisResult`（domain/inbox/advice_analysis.go）存成 `result_json`；`Validate` 要求 suggest 有 summary、next_step、且至少一題問題或回覆草稿。分析提示 `advicePromptHead` 要求只在「需要擁有者釐清、決定或回應」時 suggest。
- 提議 `AdviceProposal`（advice_proposal.go）存成 `proposal_json`，以 `ContentFingerprint` 判斷是否過時；控制台以「提議的更新」框採用或保留（detail.js `PROPOSAL_FIELDS`）。
- 建議討論 session 與主聊天共用同一組 MCP server（擁有者先前決定「討論權限比照主聊天，等 sandbox」）；本變更經擁有者 Q10 決定縮小一項：討論 session 不能寫記憶。
- 已轉待辦用 `todo_ref`；略過用 `dismissed_at`＋restore API；`resolved_by` 的 CHECK 只允許 `reeval`／`todo`，改它要重建表，所以知會卡記下後走「略過」而不是「解決」。
- `memory-index-on-demand` 提供：`memories.title/tag/expires_at/source_advice_id`、`DisplayTitle`、`Similar`、`/api/memories/tags`、驗證規則（標題 60、標籤 30、有效期 `YYYY-MM-DD`）。

## Goals / Non-Goals

**Goals:** 分析分出知會並草擬記憶；擁有者在控制台一鍵（或修改後）記下；知會卡記下即收尾；卡片看得到相關記憶與卡片；討論助手只能提議。

**Non-Goals:** Telegram 記下來；改建議表結構；回填舊卡片。

## Decisions

### 分析結果的 kind 與 memo

```json
{ "decision": "suggest", "kind": "action" | "fyi",
  "memo": { "title": "...", "content": "...", "tag": "... or null", "expires_at": "YYYY-MM-DD or null" } | null,
  "summary": "...", "facts": [], "questions": [], "next_step": "...", "reply_draft": null }
```

- `kind` 缺少時視為 `action`（舊資料與舊模型輸出相容）。skip／duplicate 必須沒有 memo。
- `fyi`：summary 與 memo（title、content 非空）必填；questions、reply_draft、next_step 可空。
- `action`：維持現行規則；memo 選填（訊息裡有值得長期記住的事實時才給）。
- memo 驗證沿用記憶規則（標題 ≤60、內容 ≤1200、標籤 ≤30、有效期格式）；memo 的文字算進 4000 字總上限。memo 不合法 → 整個結果視為分析失敗（照現行重試）。
- 提示新增：「訊息是把資訊同步給擁有者（@擁有者或直接對擁有者說）且不需要回應或行動時，用 suggest＋kind fyi，並在 memo 寫下值得記住的重點；有明確日期失效的資訊填 expires_at；title 一句話講清楚重點。」
- 系統補標籤：memo 的 `tag` 為空時，存入前填來源話題名，沒有就用來源聊天名，截 30 字；兩者都沒有就留空。
- 重新評估（advice_reeval）不改 kind 與 memo。

### 改變卡片類型

擁有者 2026-12-05 決定三種途徑都做。

- 加入待辦即轉待辦卡：`AcceptAdvice`（控制台與 Telegram 的加入待辦、助手 `mytodo_add` 帶 `advice_id` 連結時）在寫入 `todo_ref` 的同一交易把 result_json 的 `kind` 改成 `action`。之後記下來不會略過卡片，卡片照 #197 跟著待辦收尾。
- 手動切換：`POST /api/inbox/advice/{id}/kind`，body `{kind: "action"|"fyi"}`，只改 result_json 的 `kind`。建議必須開啟中，否則回 400「這則建議已處理」。改成 `fyi` 時不要求 memo，畫面沒有草稿時照「沒有 memo」的規則處理。控制台的「知會／待辦」標籤是按鈕，點了切換，切換後主按鈕跟著換。
- 討論提議：`AdviceProposal` 加 `Kind *string`，`inbox_advice_propose` 加選填 `kind`，指紋納入 kind；提議框顯示「卡片類型」欄位（知會 → 待辦），採用後才改。
- 記下來後被略過的知會卡，用提示上的「復原」恢復，再用上面任一途徑改成待辦卡；提示文字為「已記下 #231 · 卡片已收進已處理」。

### 提議修改 memo

- `AdviceProposal` 加 `Memo *AdviceMemo`；`HasContent`、`Apply`、`ContentFingerprint` 一併納入 memo。
- `inbox_advice_propose` 加選填 `memo` 物件（四個欄位，整份取代）；工具描述加上「擁有者說要記下或修改記憶內容時用 memo 提議」。
- 控制台「提議的更新」框多一個「記憶草稿」欄位，顯示舊／新（標題、內容、標籤、有效期各一行）。

### 討論 session 不能寫記憶

- 討論 session 改用獨立的工具範圍：主聊天工具全部，扣掉 `memory_add`、`memory_update`、`memory_remove`（做法比照 `ShortLivedTools` 的 `allowOnly`：討論 session 的 MCP 連線帶專屬 token，伺服器依 token 套用過濾）。`memory_list`、`memory_get`、`memory_search` 保留。
- 驗證：討論 session 對 `memory_add` 的 `tools/list` 看不到、直接呼叫回錯誤。

### 記下來 API

`POST /api/inbox/advice/{id}/memo`，body `{title, content, tag, expires_at, replace_id?}`：

- 建議必須存在、已送出、未略過、未解決（收件匣「已過期」的卡仍可記，與加入待辦、切換類型一致）。否則回 400，訊息為「這則建議已處理」。
- 沒有 `replace_id`：以 `AccessAny` 新增**全域**記憶，帶 `source_advice_id = id`；回 `{ok, memory_id}`。
- 有 `replace_id`：更新該記憶的 content、title、tag、expires_at，並把 `source_advice_id` 改成此建議；記憶不存在回 404。
- 驗證錯誤沿用記憶 API 的 400 訊息；全域筆數已滿時回「此範圍記憶筆數已達上限」。
- 寫入成功後：`kind = fyi` 的建議照「略過」處理（設 `dismissed_at`，回應帶 `dismissed: true`）；`action` 不動。
- 寫入記憶與略過在同一交易內完成。
- 寫入後照現行記憶通知 live main-chat session（全域新增 → 每個 live main chat）。

### 已記下的顯示

- `GET /api/inbox` 每則建議多 `kind`、`memo`（result_json 的值，可能為 null）與 `memories`：`[{id, display_title}]`，以 `memories.source_advice_id` 反查（單一查詢 `WHERE source_advice_id IN (...)`）。
- 待辦卡已記下時，草稿區改成「已記下 #231」加連結到情境頁該記憶，按鈕仍可再記一筆。

### 相關

`GET /api/inbox/advice/{id}/related` 回 `{memories:[{id, display_title, tag, expired, reason}], advice:[{id, summary, status, reason}]}`：

- 相關記憶：用 `memory.Similar`，目標是「memo 草稿；沒有草稿就以摘要當標題、以補標籤規則算出的標籤當 tag」。候選是全部記憶（控制台是 AccessAny），含已過期並標示，最多 3 筆。reason 為「同標籤」「標題相近」或兩者並列。
- 相關卡片：其他建議（排除自己，含已處理但還在保留期內的），同來源聊天且同話題 +2、只同聊天 +1，摘要二元組交集每個 +1；分數 ≥2，依分數、再依 id 大到小，最多 3 張。reason 為「同話題」「同群組」「內容相近」。status 為「待處理」「已轉待辦」「已處理」。
- 控制台：主欄最底部「相關 · n」，點記憶就地展開全文（`GET /api/memories` 已有），點清單裡有的卡片（待處理／已轉待辦）切換到那張建議，已處理的卡片就地展開完整摘要（淡色、標「已處理」）；沒有相關時整區不顯示。

### 控制台建議詳情

照 `dist/proto/memo.html` 的 A＋R1：

- 標題列在「建議 #id」旁加「知會」標籤；清單列標題旁也加。
- 草稿卡（紫色）位置在回覆草稿卡下方、按鈕列上方。
  - 顯示標題、內容、標籤與有效期小標籤，以及相似記憶的單選：「新增一筆」與「取代 #id 標題（已過期）」，相似用 `related` 的記憶部分。
  - 鉛筆圖示就地編輯，提供標籤建議（`/api/memories/tags`）與有效期快捷（+1 週、+1 月、永久）。
  - 「完成編輯」只改畫面上的草稿，不寫回 result_json；按「記下來」才送出。
  - 草稿區上方註明「內容來自收件匣，存之前請確認」。
- 按鈕列：
  - 知會卡：「記下來」（主）、「加入待辦」、「略過」。
  - 待辦卡：「加入待辦」（主）、「記下來」、「略過」。
  - 沒有 memo 的卡片不顯示草稿卡；按「記下來」時展開同一個編輯表單，以摘要（截 60 字）當標題、摘要加事實當內容、補標籤規則的標籤預填。
- 記下成功：
  - 知會卡收進已處理，提示「已記下 #231」附「復原」（restore 卡片，記憶保留）。
  - 待辦卡草稿區改為「已記下 #231」。

### Telegram

建議通知文字對 `fyi` 在開頭加「【知會】」，按鈕與流程不變。

## Implementation Contract

**行為**：見各 spec delta。

**介面／資料**：
- result_json 加 `kind`、`memo`；proposal_json 加 `memo`。
- 新 API `POST /api/inbox/advice/{id}/memo`、`GET /api/inbox/advice/{id}/related`。
- `GET /api/inbox` 加 `kind`、`memo`、`memories`。
- `inbox_advice_propose` 加 `memo`。
- 討論 session 的工具範圍扣掉記憶寫入工具。

**失敗模式**：
- memo 不合法 → 分析失敗重試。
- 記下 API 的驗證失敗或筆數滿 → 400，不略過卡片。
- 交易失敗 → 記憶與略過都不發生。

**驗收**：
- domain 單元測試：fyi 驗證、kind 預設、memo 驗證、補標籤、proposal memo 指紋。
- 分析提示快照測試。
- 記下 API 單元與 controller 測試：新增、取代、fyi 略過、action 不動、已處理 400、筆數滿。
- related 單元測試：記憶與卡片的分數與排序。
- MCP 測試：討論 token 看不到記憶寫入工具；propose memo。
- `scripts/test-views.cjs`：知會標籤、草稿卡、編輯、記下後狀態、相關區。
- 契約測試（`GOWORK=off`）。

**範圍**：
- 在內：上述。
- 不在內：Telegram 記下來、資料表結構變更。

## Risks / Trade-offs

- [分析把需要回應的訊息誤判為 fyi] → 每張卡仍有「加入待辦」；fyi 只改主按鈕，不自動收尾。
- [記憶草稿內容源自不受信任的訊息] → 只有擁有者按「記下來」才寫入；討論助手只能提議；注入時只帶標題。
- [全域記憶筆數上限 100] → 記下 API 回清楚錯誤；情境頁可清理過期記憶。
- [討論 session 專屬 token 改動 MCP 連線] → 只影響新開的討論 session；既有 session 下次重開才套用，驗收用新討論。

## Migration Plan

- 無資料表變更，舊建議沒有 kind，視為 action。
- 回滾：程式回退即可；result_json 多出的欄位會被舊程式忽略。
