## Context

- 建立排程的唯一路徑是 MCP `schedule_add`（`src/mcp/tools.rs`），驗證寫在該函式內：必填欄位、`kind`／`sphere` 合法值、static 不可帶 agent 欄位、agent 必須在已啟用 catalog、專案名稱解析、`next_after` 計算首次觸發且不可已過期、未帶 thread 時以該 chat 唯一 active session 補上，最後呼叫 `UserData::add_schedule`。
- 一次性 LLM 呼叫已有先例：`src/inbox/classifier.rs` 的 `AcpRequestClassifier` 實作 `RequestClassifier` trait，每次開 `SessionMode::Bypass`、不掛 MCP、拒絕所有權限的短命 ACP session，收集 `TextChunk` 後關閉；agent 透過 `resolve_enabled_agent` 解析。
- `SettingsState`（`src/settings/state.rs`）以 provider 欄位注入外部依賴（例如 `recent_dialogs_provider`），測試以假實作替換。
- 前端：總覽／行事曆的「＋ 新增待辦」卡片（`#quick-add-container`，`src/static/js/planning/todos.js`）由 `showTool` 依工具顯示；排程頁目前沒有右下按鈕。規則白話與時間格式在 `src/static/js/schedule/rule.js`。
- `cron` 規格：recurring 為 5 欄 cron（以 `scheduler.timezone` 解讀），一次性為本地時間 `YYYY-MM-DD HH:MM`。

## Design Source

- Source：`docs/design/mockups/ComboSchedules.dc.html`（排程畫板的「新增排程」卡片），規則見 `docs/design/console.md` §2-7、§2-8。
- Cache：`.spectra/design-cache/schedule-nl-create/ComboSchedules.dc.html`

| 元素 | 值 |
| --- | --- |
| 右下按鈕 | `＋ 新增排程`，高 44px，padding `0 18px`，圓角 999px，底 `#18181B` 字 `#FFFFFF` 14px，陰影 `0 6px 18px rgba(0,0,0,0.18)`；位置與「＋ 新增待辦」相同（版本標籤上方） |
| 卡片 | `role="dialog"`，寬 480px、`max-width: calc(100vw - 32px)`，白底，邊 `#E4E4E7`，圓角 12px，陰影 `0 12px 32px rgba(0,0,0,0.14)`，padding 16px，gap 12px |
| 卡片標題 | `新增排程` 13px/600；說明 `用一句話描述，大腦會整理成排程，建立前讓你確認。` 12px `#52525B` |
| 輸入框 | textarea 14px 行高 1.7，padding `10px 12px`，邊 `#18181B`，圓角 8px，min-height 180px，max-height 50vh；placeholder `例如：每週一早上 9 點提醒我寫週報。可以多寫一點細節，例如要整理哪些內容、用什麼格式回報。` |
| 底列 | 左側提示 12px `#52525B`（`Ctrl+Enter 送出 · Esc 關閉`）；右側 `取消`（白底邊 `#D4D4D8`）、`交給大腦整理`（底 `#18181B` 字白，輸入為空時停用） |
| 等待 | 轉圈 12px（`.spin`，動畫包在 reduced-motion 內）＋ `大腦正在整理「<句子>」… 可以先去處理其他項目。`，color `#3F3F46`；按鈕只剩 `取消` |
| 確認區 | 標題 `確認這個排程` 13px/600；欄位格 `grid-template-columns: 72px 1fr`、gap `8px 12px`、13px、padding 12px、底 `#FAFAFA`、邊 `#E4E4E7`、圓角 8px；標籤色 `#52525B` |
| 確認按鈕 | `重新描述`（白底邊 `#D4D4D8`）、`建立排程`（底 `#18181B` 字白）；13px，padding `6px 12px`，圓角 6px |

畫板的確認區是唯讀；本變更依使用者決定改為可編輯（欄位以輸入元件呈現，沿用上表的格線與字級）。

## Goals / Non-Goals

**Goals:**

- 在控制台以一句話新增排程，建立前可修正大腦整理錯的欄位而不必再問大腦。
- MCP 與網頁的建立行為一致。

**Non-Goals:**

- 詳情頁修改時間或規則；確認卡上的個人／工作、話題、專案、模型欄位；背景輪詢與草稿保存。

## Decisions

### 草稿以大腦 agent 的短命 session 產生

新增 `ScheduleDrafter` trait（`async fn draft(&self, sentence: &str, ctx: &DraftContext) -> Result<ScheduleDraft, DraftError>`）與 `AcpScheduleDrafter`，比照 `AcpRequestClassifier`：用 `config.brain.agent`（模型 `config.brain.model`）以 `SessionMode::Auto`（權限詢問必須送到 `DenyPermissions` 並被拒絕）、工作目錄為每次新建並於結束時刪除的空暫存資料夾、不掛 MCP 開 session，送出草稿 prompt，收集文字後關閉。`SettingsState` 新增 `schedule_drafter: Option<Arc<dyn ScheduleDrafter>>`，`main` 在 store 就緒時注入；設定模式為 `None`，接口回 503。替代方案是另設專用 agent，需多一個設定欄位，未採用。

### 草稿 prompt 與輸出

`DraftContext` 含：目前本地時間與 `scheduler.timezone`、允許聊天清單（chat id 與 label）、主場（`chat.group_id`＋`home_thread_id`）、已啟用 agent 名稱、大腦 agent 名稱、已啟用專案名稱。prompt 要求只輸出一個 JSON 物件：

```json
{"title":"…","kind":"static|agent","prompt":"…","is_recurring":true,"cron":"0 9 * * 1","sphere":"personal|work","chat_id":"…","agent_type":null,"project":null}
```

或無法整理時 `{"error":"<原因>"}`。解析取輸出中第一個完整 JSON 物件。規則：沒指名聊天用主場；只能用允許清單的 chat id；`kind=agent` 未指名 agent 時用大腦 agent；判斷不出個人／工作用 `personal`；`prompt` 為 static 時要送出的文字、agent 時交給 agent 的指令。

解析後在伺服器端補齊：`message_thread_id` 為主場時填 `home_thread_id`；`agent_model` 一律 null。再以共用驗證檢查並計算 `next_run`；驗證失敗回 422 並帶原因，前端顯示並保留句子。

### 共用建立驗證

新增 `src/schedule_create.rs`：`validate_new_schedule(input, ctx) -> Result<ValidatedSchedule, String>` 與 `create_schedule(store, validated)`，包含 `schedule_add` 現有全部規則與錯誤文字；`schedule_add` 改呼叫它。網頁路徑另加「`chat_id` 必須在 `chat.allowed`」。thread 補齊規則（呼叫端未帶時用唯一 active session）只用於 MCP；網頁一律以請求中的 `message_thread_id` 為準。

### 預覽接口不經大腦

`POST /api/schedules/preview` 接受 `{ cron, is_recurring }`，回 `{ ok: true, next_run }`（UTC `YYYY-MM-DD HH:MM:SS`）或 `{ ok: false, error }`（格式錯誤、時間已過），HTTP 200 與 400。

### 同步等待與取消

`POST /api/schedules/draft` 在 handler 內 `tokio::time::timeout(120s, drafter.draft(..))`；逾時回 504 `大腦整理逾時，請再試一次或換個說法`。客戶端中止連線時 axum 丟棄 handler future，`AcpScheduleDrafter` 必須在 drop 時關閉 session（以 RAII guard 或 `Drop` 保證）。同時間只允許一個草稿請求，進行中再收到請求回 409 `已有一個排程正在整理`。

### 確認卡規則編輯器

`src/static/js/schedule/create.js` 把草稿 `cron` 解析為結構：

| 重複方式 | cron | 編輯欄位 |
| --- | --- | --- |
| 一次 | `YYYY-MM-DD HH:MM`（`is_recurring=false`） | 日期、時間 |
| 每天 | `M H * * *` | 時間（可多個） |
| 週一至五 | `M H * * 1-5` | 時間（可多個） |
| 每週幾 | `M H * * d[,d…]` | 星期勾選、時間（可多個） |
| 每月幾日 | `M H D * *` | 日（1–31）、時間（可多個） |

多個時間必須分鐘相同（cron 為分鐘×小時交叉）；不同時顯示錯誤 `多個時間的分鐘必須相同`。草稿 cron 不屬上表時顯示「進階（cron）」文字欄。任何規則欄位變動後 300ms 內呼叫 preview 更新「下次執行」，錯誤顯示在規則列下方並停用「建立排程」。

## Implementation Contract

**Behavior**

- 排程頁右下顯示 `＋ 新增排程`（其他工具不顯示）；按下開卡片並聚焦輸入框；Esc 或 `取消` 關閉；Ctrl+Enter 等同 `交給大腦整理`。
- 送出後顯示等待狀態；切換工具不中斷；`取消` 中止請求並關閉卡片。
- 成功進入確認區，欄位：標題（文字）、執行方式（按鈕組 `提醒`／`Agent`）、Agent（執行方式為 Agent 時，下拉列出已啟用 agent）、重複（規則編輯器）、下次執行（唯讀，依 preview）、傳到（按鈕組，允許清單）、內容（textarea；標籤依執行方式為 `送出文字` 或 `交給 Agent 的指令`）。
- `重新描述` 回到輸入狀態並保留原句；`建立排程` 送 `POST /api/schedules`，成功後關閉卡片、`openScheduleDetail(<新 id>)`、`role="status"` 提示 `已建立`；失敗在確認區顯示錯誤並保留所有欄位。

**Interface**

- `POST /api/schedules/draft` `{ sentence }` → 200 `{ ok, draft: { title, kind, prompt, is_recurring, cron, sphere, chat_id, message_thread_id, agent_type, project, next_run } }`；400 句子為空；409 進行中；422 `{ ok:false, error }` 大腦拒絕或草稿驗證失敗；503 未就緒；504 逾時；502 agent 執行錯誤。
- `POST /api/schedules/preview` `{ cron, is_recurring }` → 200 `{ ok, next_run }`／400 `{ ok:false, error }`。
- `POST /api/schedules` `{ title, kind, prompt, is_recurring, cron, sphere, chat_id, message_thread_id, agent_type, agent_model, project }` → 201 `{ ok, schedule }`（同 `GET /api/schedules/{id}` 形狀）；400 `{ ok:false, error }`。
- 三支接口與既有設定 API 相同的 same-origin 保護。

**Failure modes**

- 大腦輸出不含 JSON 或欄位不合法：422 `大腦沒有整理出可用的排程：<原因>`。
- drafter 未注入（設定模式）：503。
- 前端任何失敗：錯誤以紅底區塊顯示在卡片內，不清空輸入。

**Acceptance criteria**

- `cargo test`：共用驗證單元測試（沿用 `schedule_add` 既有案例）、草稿輸出解析（JSON 前後有文字、`{"error"}`、缺欄位、非允許聊天）、三支接口以假 drafter 測試（成功、409、422、504 以極短逾時注入、503）。
- `node scripts/test-control-panel.cjs`：按鈕只在排程頁、卡片開關與 Esc、等待與取消（斷言請求被中止）、確認區各欄位、規則編輯器 5 種形狀與進階 cron、多時間分鐘不同的錯誤、preview 更新下次執行、建立送出的 body、建立後選定新排程、建立失敗保留欄位、390 寬無水平溢位。
- MCP `schedule_add` 既有測試不改期望值且通過。

**Scope boundaries**

- In：上述接口、drafter、共用驗證、排程頁新增卡片、文件。
- Out：`PUT /api/schedules/{id}` 改時間；Telegram 端行為；大腦日常 session。

## Risks / Trade-offs

- [大腦輸出格式不穩] → 只取第一個 JSON 物件並以共用驗證把關，失敗時保留句子可重試。
- [每次草稿都啟動一個 agent 程序] → 啟動成本約數秒（估計，以實機第一次草稿的耗時確認）；同時間只允許一個草稿。
- [規則編輯器只涵蓋常見形狀] → 其他 cron 以進階文字欄編輯，preview 即時驗證。
