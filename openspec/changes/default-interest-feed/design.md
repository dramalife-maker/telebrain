## Context

- 排程表 `schedules`：
  - `kind` 是 `static` 或 `agent`。
  - 欄位：`prompt`、`cron`、`is_recurring`、`chat_id`、`message_thread_id`、`sphere`、`agent_type`、`agent_model` 等。
  - 排程已搬到 agent home（2026-12-04），由 application/schedule 的命令建立。
- 排程送到主聊天，需要主聊天目的地（`chat.admin_id`、`group_id`、`home_thread_id`）。首次設定完成前沒有目的地。
- 長期記憶工具 `memory_list`／`memory_search` 在主聊天 agent 可用。網路搜尋是 agent 自己的工具（Claude 的 WebSearch 等），排程照現行權限執行。

## Decisions

### 預設排程內容

- `title`：`興趣動態`
- `kind`：`agent`
- `cron`：`30 8 * * *`（台灣時間）
- `is_recurring`：1
- `sphere`：`personal`
- 目的地：與主聊天相同。
- `agent_type`／`agent_model`：空白，用預設的主聊天 agent。
- `prompt`：

```
為我整理今天的興趣動態。
1. 先用 memory_list／memory_search 了解我的興趣、專案與標籤。
2. 挑 3 到 5 個主題，各用網路搜尋找 1 則最近 24 小時內真正重要的更新。
3. 每則一行重點，附來源連結；依主題分組。
語氣清楚直接、讓人一眼能掃完；不誇大、不用聳動或標題黨的字眼；不確定的不要寫。
沒有值得看的，就只回「今天沒有值得看的動態」。
```

### 只建立一次

- 新 app_settings 鍵 `state.schedule_interest_feed_seeded`，布林值，預設 false。設定表的一般鍵會被設定頁整份存回、而且會讓資料庫算成「已有設定」；沒有 `state.` 前綴就不能是 Config 以外的旗標，所以沿用「下一步清單收起」的狀態旗標做法（設定存檔不寫、不清）。proposal 與 spec 中的 `schedule.interest_feed_seeded` 即指這個鍵。
- 檢查時機：啟動完成時、套用設定之後。
- 條件：鍵為 false，而且主聊天目的地可用。
- 動作：用既有的建立排程命令建立上面那條排程，成功後把鍵設為 true。
- 建立失敗只記日誌，鍵維持 false，下次再試。
- 擁有者暫停或刪除排程，都不會改回這個鍵，所以不會重建。

## Implementation Contract

- **行為**：見 schedule-management spec delta。
- **驗收**：
  - 單元測試：
    - 有目的地且未建立過時，建立一條、鍵變 true。
    - 已建立過（鍵為 true）時不再建立，包括排程已被刪除的情況。
    - 沒有目的地時不建立。
    - 建立失敗時鍵維持 false。
  - 契約測試（`GOWORK=off`）：首次設定完成後，排程列表出現「興趣動態」。
  - 不實際跑網路搜尋。
- **範圍**：只有建立預設排程；不碰排程執行流程。

## Risks / Trade-offs

- [記憶太少，興趣判斷不準] → 指令允許回「今天沒有值得看的動態」；擁有者可以改指令或刪除排程。
- [每天固定花一次 AI 費用] → 擁有者可以暫停；預設時間只有一次。
