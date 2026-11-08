# 控制台改版：實作差距盤點

依 `docs/design/console.md` 與 `docs/design/mockups/`，對照目前 `src/static/`、`src/settings/handlers.rs`、`src/db/schema.sql`（2026-11-07 盤點）。
標記：✅ 已有，只需換前端 ｜ 🟡 部分有，要補欄位或接口 ｜ 🔴 沒有，需新增後端 ｜ ❓ 需作者決定

## 1. 全站

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| bot 狀態、版本、已運行時間 | `GET /api/status`（mode、reason、version、uptime_seconds） | ✅ | 「無法連線」由前端在 fetch 失敗時判斷 |
| 大腦 agent／模型 | `GET /api/brain` | ✅ | |
| 設定變更狀態（未儲存／已儲存待套用） | `GET/PUT /settings/api/config`、`POST /settings/api/apply` | ✅ | `settings_pending_apply` 旗標由後端提供，前端追蹤待套用分組與未儲存欄位數 |
| 收件匣待處理數 | 無 | 🔴 | 依賴第 4 節的收件匣接口 |

## 2. 總覽＋行事曆

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 待辦列表、新增、完成、取消 | `GET/POST /api/todos`、`PATCH /api/todos/{id}`（status: open／doing／done／cancelled） | ✅ | 快速新增卡片與頁內新增，Undo 提示可復原 |
| 待辦「進行中」狀態 | `todos.status` CHECK 放寬含 `doing`，`ensure_todos_allow_doing` migration | ✅ | `mytodo_start`、`mytodo_list` 支援，總覽 ◐ 標記，行事曆色條與循環切換 |
| 總覽週列與狀態分欄 | 本週週一至週日週列、逾期／選定日／未排日期分欄 | ✅ | 點選日期切換下方清單，未排日期可摺疊 |
| 月曆（色條狀態＋排程，一天多次只列第一次） | `GET /api/calendar?from=…` 回傳 active + done 待辦與排程 | ✅ | 依狀態色條與圖例，超過上限顯示「還有 N 項」，點排程開抽屜 |
| agent 進行中（標題、下次檢查、嘗試次數） | `GET /api/followups` | ✅ | |
| 收件匣送往外部工具時註明去處 | 設定裡有待辦目的地 | ✅ | 前端讀 config 即可 |

## 3. 設定

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 各組設定讀寫、套用並重啟 | config GET/PUT、apply | ✅ | 純前端改版（先讀後改、八個分組雙欄） |
| 秘密欄位「更換」 | config | ✅ | `GET /settings/api/config` 回傳末四碼提示與遮罩值，前端鎖定並提供更換輸入 |
| 個人帳號登入 | `user-client/status、start、code、password` | ✅ | 收件匣規則先讀後改列，點擊展開登入步驟 |
| 白名單、從最近對話挑選 | `GET /settings/api/inbox/recent-dialogs`；白名單在 config | ✅ | 獨立分組（`whitelist`），含私訊／群組分頁與最近對話挑選 |
| 模型（每 profile、搜尋、刷新、即時勾選） | `GET /api/models?profile=`、`PUT /api/models/toggle` | ✅ | profile 分頁（分頁計數、搜尋、顯示全部、刷新、勾選即時生效反饋） |
| Agent 列表與編輯 | 在 config 內（`agents` 表） | ✅ | 可搜尋、可展開清單，支援啟用／停用切換與刪除確認（含改為停用） |
| 允許的聊天清單 | 在 config 內（`chat.allowed` 表） | ✅ | 可收合摘要列、展開編輯、刪除確認 |
| 日誌每 3 秒更新 | `GET /api/logs` | ✅ | |

## 4. 收件匣

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 待確認候選列表 | 邏輯在 `src/inbox/`（`InboxRecord`、`confirm_add`、`confirm_dismiss`），**沒有 HTTP 接口** | 🔴 | 新增 `GET /api/inbox`（候選＋建議＋已過期、待處理數） |
| 加入待辦（含處理中狀態）、略過、復原略過 | 同上 | 🔴 | `POST /api/inbox/candidates/{id}/accept`、`/dismiss`；accept 可能較久，回傳 202＋輪詢或直接等待 |
| 建議列表與詳情（摘要、事實、下一步、待釐清問題、草稿） | `inbox_advice_batches.result_json`、`status` | 🟡 | 資料已有；需要讀取接口與略過接口（status → ignored） |
| 已過期（未處理滿 7 天） | advice 有 `expired` 狀態 | 🟡 | 候選的過期規則要確認 |
| 建議討論面板（與 Telegram 同一串） | 建議以 `sent_message_id` 送出，討論靠在 Telegram 回覆 | 🔴 | 需要：①讀取該則建議之後的回覆串；②從控制台送訊息進同一串並觸發大腦；③大腦回傳「新草稿／已回答的問題」結構化結果。建議獨立成一個 Spectra 變更 |

## 5. 排程

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 列表、依狀態篩選 | `GET /api/schedules?status=` | 🟡 | 狀態只有 active／done；設計有「已暫停」「上次失敗」 |
| 詳情與編輯（標題、類型、聊天、話題、Prompt、Agent、模型） | `GET/PUT /api/schedules/{id}` | ✅ | 專案欄位是否可改要確認（PUT 目前無 project） |
| 模型跟隨 Agent | `agent_type`、`agent_model` | ✅ | 「跟隨 Agent」= `agent_model` 為 NULL |
| 暫停／恢復 | 無 `paused` 狀態 | 🔴 | 加 `paused`：schema、排程器略過、PUT 或專用接口 |
| 刪除 | 無 DELETE | 🔴 | `DELETE /api/schedules/{id}` |
| 上次執行時間與失敗原因 | schedules 表無 last_run／last_error | 🔴 | 加欄位，由排程器寫入 |
| 網頁新增（一句話交給大腦整理→確認→建立） | 只能在 Telegram 新增 | 🔴 | `POST /api/schedules/draft`（大腦解析、不寫入）＋ `POST /api/schedules`（確認後建立） |

## 6. 情境（原「資料」）

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 全域／聊天記憶 | `memories`：`chat_id` NULL＝全域，有值＝綁定聊天（＋thread） | ✅ | |
| **專案記憶** | memories 沒有 project_id | ❓ | 決定：①加 `project_id` 欄位（大腦注入記憶時也要依專案篩選）；或 ②設計拿掉「這裡的記憶」區塊，專案只顯示設定＋對話紀錄 |
| 記憶 CRUD | `GET/POST /api/memories`、`PUT/DELETE /api/memories/{id}` | ✅ | |
| 依情境篩選 | 前端可用 chat_id 分組 | ✅ | 聊天名稱需要 chat_id→名稱對照（可從 chat_allowed／inbox 名稱表取得） |
| 專案 CRUD、啟用、可寫、別名 | `/api/projects`（projects 表有 aliases、enabled、writable） | ✅ | 確認 PUT 是否允許改 writable（schema 註解提到放開權限只能從指令列做，**這是安全決策**，網頁開放可寫前請確認） |
| 對話紀錄（唯讀） | `GET /api/sessions`（SessionSummary 含 project_name、summary、updated_at） | ✅ | |

## 7. 首次設定

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 儲存 token、啟動 | config PUT、apply | ✅ | |
| 偵測最近傳訊給 bot 的對話，自動填管理員與群組 ID | 無 | 🔴 | `POST /settings/api/setup/detect`：在設定模式下以 token 呼叫 getUpdates，回傳對話清單（私訊／群組、ID、名稱） |
| token 格式檢查 | 前端 | ✅ | 可另加 getMe 驗證 |

## 建議的 Spectra 變更順序

1. **console-shell**：外觀 tokens、頂部導覽、全站狀態、右下版本標籤、雙欄版型元件（✅ 為主，含「已儲存待套用」旗標 🟡）
2. **console-overview-calendar**：總覽＋行事曆＋快速新增（✅）
3. **console-settings-readfirst**：設定改為先讀後改、分組雙欄、秘密欄位遮罩（✅）
4. **console-context-page**：情境頁（先決定專案記憶 ❓ 與網頁可寫權限）
5. **console-setup-detect**：首次設定＋偵測接口（🔴）
6. **inbox-http-api**＋**console-inbox**：收件匣接口與頁面（🔴）
7. **schedule-lifecycle**：暫停、刪除、上次執行／失敗（🔴），再做 **console-schedules**
8. 之後：**schedule-nl-create**、**inbox-advice-thread**（🔴）

每個變更：`spectra-propose`（引用 `console.md` 與對應 mockup）→ `spectra-apply` → `restart-telebrain` → 1440／1024／390 檢查 → `spectra-verify` → `spectra-archive`。
