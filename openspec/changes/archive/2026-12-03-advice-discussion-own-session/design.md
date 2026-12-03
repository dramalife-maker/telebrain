## Context

主動建議的討論目前在主對話裡進行：控制台送出的訊息由 bot 以「回覆建議訊息」送到主對話，再以假的 Telegram 訊息交給大腦（`services/conversation/discussion.go` 的 `Enqueue`）；Telegram 上回覆建議訊息也走同一條路。大腦以 `(chat, thread)` 為鍵找 slot，討論回合由 `runDiscussion` 把主對話的 session 換成「每個工具都徵詢」的版本跑一輪再換回。結果：

- 所有建議與主對話共用一把回合鎖，一次只回答一則；`Brain.Busy(chat, thread)` 對每則建議都回同一個值。
- 討論內容與讀過的檔案都留在主對話的 agent session 裡。
- `send_message` 的回覆通道（`domain/relay`）以 `(chat, thread)` 為鍵，agent 從訊息標籤裡讀 chat_id／thread_id 帶進工具參數。
- `adviceReadGate` 以 slot 鍵查詢進行中的建議回合（`Brain.turns`）。

## Goals / Non-Goals

**Goals:**

- 每則建議一個專屬的大腦 session，控制台與 Telegram 的回覆都進它。
- 專屬 session 可跨輪、跨重啟以 resume 接續。
- 不同建議、建議與主對話可同時回答；同一則建議依序回答。
- `busy` 只反映該則建議。
- 專屬 session 的權限比照未綁專案的主對話 session（擁有者 2026-12-03 決定）。

**Non-Goals:**

- 同時回答上限。
- 專屬 session 綁專案、帶主對話 memories／briefing／摘要／system prompt。
- 搬移舊的討論脈絡；Telegram 呈現方式不變。

## Decisions

### 專屬 session 以建議 id 區分 slot

slot 鍵加上建議 id（0 表示一般對話）。專屬 slot 的 chat/thread 仍是建議的 home chat／home thread，用來送佔位訊息與回覆；回合鎖、`Busy`、閘門的回合登記都以含建議 id 的鍵查。一般訊息的路由不變。

### 每輪開啟、回合結束即關閉

專屬 session 不常駐：每輪開啟（有紀錄就 resume，否則開新），回合結束後關閉 agent 行程並保存 session 紀錄。不設上限時，同時存在的 agent 行程數等於正在回答的建議數，不會因為討論過的建議越來越多而累積閒置行程。代價是每輪多一次 resume 的啟動時間。

### session 紀錄存在新表 inbox_advice_sessions

依 dev:dba 審查採獨立資料表，不加欄位到 `inbox_advice_batches`：外鍵已開啟可用 `ON DELETE CASCADE`；`inbox_advice_batches` 已被兩張表參照，新外鍵不增加重建成本；`inbox_advice_batches` 對應 `inbox`、`advice-thread` 兩個即時事件主題，把每輪寫入放在批次表會讓控制台無謂重抓，新表不列入 `services/events/tables.go` 的對照就不發事件。

```sql
CREATE TABLE IF NOT EXISTS inbox_advice_sessions (
    advice_id      INTEGER PRIMARY KEY REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
    agent          TEXT NOT NULL CHECK (length(trim(agent)) > 0),
    acp_session_id TEXT NOT NULL CHECK (length(trim(acp_session_id)) > 0),
    updated_at     TEXT NOT NULL DEFAULT (datetime('now'))
);
```

寫入（每輪結束，agent 回報 session id 之後）：

```sql
INSERT INTO inbox_advice_sessions (advice_id, agent, acp_session_id, updated_at)
VALUES (?, ?, ?, datetime('now'))
ON CONFLICT (advice_id) DO UPDATE SET
    agent = excluded.agent, acp_session_id = excluded.acp_session_id, updated_at = excluded.updated_at;
```

讀取（每輪開始），已解決的建議不回傳：

```sql
SELECT s.agent, s.acp_session_id FROM inbox_advice_sessions s
JOIN inbox_advice_batches b ON b.id = s.advice_id
WHERE s.advice_id = ? AND b.resolved_at IS NULL;
```

### agent 的選擇

開新的專屬 session 用設定的大腦 agent（`Brain.Agent`）。有紀錄時以紀錄的 agent resume；紀錄的 agent 已不是啟用中的 agent 或 resume 失敗時，改用設定的大腦 agent 開新的 session 並覆寫紀錄。任何 agent 都可以討論，不再檢查 `domain.RequireGated`。

### 開新時的引導

專屬 session 開新時不送任何引導：不送專案 system prompt（不綁專案）、主對話的 briefing、memories、摘要，也不送主對話 sessions 紀錄的 system prompt。建議內容（`inbox.DiscussionNote`）照舊在每輪訊息前附上；不再附 `inbox.AdviceReadNote`。工作目錄為大腦工作目錄，不綁專案。

### 權限比照主對話

專屬 session 以未綁專案的主對話 session 相同的方式開啟：同樣的 agent 啟動參數、permission gate 與 MCP 設定（含 agent 自己的外部 MCP），不切換成每個工具都徵詢，不掛 `adviceReadGate`，不檢查 gated backend。`runDiscussion` 的「換成 askEveryTool session 再換回」流程、`beginAdviceTurn`／`turns` 登記、`adviceReadGate`、`reachesSecret` 在討論回合不再使用；沒有其他呼叫者的就刪除。建議分析與重新評估（`IsolatedTurn`）不變。

### 回覆通道與主對話分開

專屬回合的 `send_message` 回覆不得被同時進行的主對話回合取走，反之亦然。做法：專屬回合交給 agent 的訊息標籤帶專屬的回覆鍵（例如 thread_id 欄位為 `advice-<id>`），`takeReply`／`silentTurn` 以同一個鍵取回覆；實際送到 Telegram 的位置仍用建議的 home chat／home thread。實作時先確認 `FlexibleID` 與 MCP 工具接受這種值，不接受就改為在 relay 鍵加上建議 id，維持同一個需求。

## Implementation Contract

**Behavior**

- 控制台在建議 #12 送出 → bot 照舊在主對話回覆並記錄；大腦在 #12 的專屬 session 回答，回答以回覆出現在主對話並記為 #12 的討論。
- Telegram 主對話回覆建議 #12 的訊息或其討論訊息 → 同上，進 #12 的專屬 session。
- #12 回答中：#15 的 `busy` 為 false、在 #15 送出立刻開始回答；主對話的一般訊息也立刻開始回答。
- #12 連續兩則訊息 → 依序回答，第二則開始時已看得到第一輪的脈絡（resume）。
- 重啟 telebrain 後在 #12 再送 → resume 同一個 agent session。
- 已解決的建議沒有討論入口（現況）；即使收到回覆也不 resume 舊 session。

**Interface / data shape**

- 新表 `inbox_advice_sessions`（DDL 如上），repository 方法：依建議 id 讀取（排除已解決）、upsert。
- `Brain.Busy` 改為接受建議 id（或新增 `AdviceBusy(adviceID)`）；`services/conversation/discussion.go` 的 port 與 `GetAdviceThread` 改用它。
- `GET /api/inbox/advice/{id}/thread` 欄位不變。

**Failure modes**

- 開啟或 resume 失敗：照現行錯誤回覆流程，錯誤記在該則討論，不影響主對話 session。
- 寫入 session 紀錄失敗：記 log，不影響已送出的回答；下一輪開新的 session。
- 回合逾時：關閉專屬 session，紀錄保留，下一輪 resume。

**Acceptance criteria**

- 單元測試：兩則建議同時回答（以注入延遲的假 backend 讓 #12 卡住，#15 在 #12 結束前完成）；#12 卡住時主對話一般訊息完成；同一則建議兩則訊息依序；`Busy` 只對回答中的建議為 true；新 session 未收到 briefing／memories／摘要；第二輪以紀錄的 session id resume；紀錄的 agent 停用時改開新的；專屬回合與主對話回合同時 `send_message` 時各自拿到自己的回覆；專屬 session 的 gate 與 askEveryTool 設定和未綁專案的主對話 session 相同；cursor agent 可以討論。
- migration 測試依 dev:dba 清單（存在與外鍵 CASCADE、重跑無變化、空白值違反 CHECK、未知 advice_id 違反外鍵、upsert 只留一列、刪批次連帶刪除、schema.sql 一致、`TopicsOfTables(["inbox_advice_sessions"])` 為空）。
- 前端：`scripts/test-views.cjs` 情境「#12 送出後切到 #15 不顯示思考提示，切回 #12 仍顯示」。

**Scope boundaries**

- In scope：大腦 slot 鍵與討論回合、回覆通道鍵、session 紀錄表與 repository、討論 busy、移除討論回合的唯讀閘門與相關死碼、契約測試 `Test_Inbox_Advice_DiscussionReadGate` 移除、必要的前端修正。
- Out of scope：同時上限、主對話 session 行為、建議分析與重新評估的 isolated 回合、Telegram 呈現、舊脈絡搬移。

## Risks / Trade-offs

- [多個 agent 行程同時跑] → 擁有者決定不設上限；回合結束即關閉，閒置不累積。
- [別人寫的原文進入完整權限的 session，prompt injection 可能讓大腦改檔、執行指令或用 MCP 對外送出] → 擁有者 2026-12-03 知悉後決定比照主對話。
- [專屬 session 看不到主對話脈絡與 memories] → 擁有者決定不帶；建議內容與來源快照每輪附上。
- [每輪 resume 多一次啟動時間] → 接受；換取不常駐行程。
- [改版前已在主對話討論過的建議，第一輪看不到先前大腦讀過的內容] → 討論紀錄仍在控制台與 Telegram，擁有者可補充。

## Migration Plan

- 新增 migration 建立 `inbox_advice_sessions`，同步 `schema.sql`。只新增資料表，不動既有資料；回滾時刪除該表即可，主流程不依賴它存在以外的資料。
