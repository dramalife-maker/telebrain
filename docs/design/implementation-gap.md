# 控制台改版：實作差距盤點

> 歷史文件：2026-11-07 針對已移除的 Rust 實作所做的盤點，檔案路徑（`src/…`）屬於當時的專案；對應的前端現在在 `views/`。

依 `docs/design/console.md` 與 `docs/design/mockups/`，對照目前 `src/static/`、`src/settings/handlers.rs`、`src/db/schema.sql`（2026-11-07 盤點）。
標記：✅ 已有，只需換前端 ｜ 🟡 部分有，要補欄位或接口 ｜ 🔴 沒有，需新增後端 ｜ ❓ 需作者決定

## 1. 全站

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| bot 狀態、版本、已運行時間 | `GET /api/status`（mode、reason、version、uptime_seconds） | ✅ | 「無法連線」由前端在 fetch 失敗時判斷 |
| 大腦 agent／模型 | `GET /api/brain` | ✅ | |
| 設定變更狀態（未儲存／已儲存待套用） | `GET/PUT /settings/api/config`、`POST /settings/api/apply` | ✅ | `settings_pending_apply` 旗標由後端提供，前端追蹤待套用分組與未儲存欄位數 |
| 收件匣待處理數 | `GET /api/inbox`（pending_count） | ✅ | 完成（`console-inbox`） |

## 2. 總覽＋行事曆

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 待辦列表、新增、完成、取消 | `GET/POST /api/todos`、`PATCH /api/todos/{id}`（status: open／doing／done／cancelled） | ✅ | 快速新增卡片與頁內新增，Undo 提示可復原 |
| 待辦「進行中」狀態 | `todos.status` CHECK 放寬含 `doing`，`ensure_todos_allow_doing` migration | ✅ | `mytodo_start`、`mytodo_list` 支援，總覽 ◐ 標記，行事曆色條與循環切換 |
| 總覽週列與狀態分欄 | 本週週一至週日週列、逾期／選定日／未排日期分欄 | ✅ | 點選日期切換下方清單，未排日期可摺疊 |
| 月曆（色條狀態＋排程，一天多次只列第一次） | `GET /api/calendar?from=…` 回傳 active + done 待辦與排程 | ✅ | 依狀態色條與圖例，超過上限顯示「還有 N 項」，點排程開抽屜 |
| agent 進行中（標題、下次檢查、嘗試次數） | `GET /api/followups` | ✅ | |
| 總覽收件匣入口（待處理統計、一鍵前往） | 總覽右側欄新增收件匣入口，共用輪詢結果 | ✅ | 完成（`overview-inbox-entry`） |
| 收件匣送往外部工具時註明去處 | 待辦目的地設定已移除（待辦一律寫本地，外部同步用連結器） | — | 功能已刪除（`remove-inbox-todo-destination`） |

## 3. 設定

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 各組設定讀寫、套用並重啟 | config GET/PUT、apply | ✅ | 純前端改版（先讀後改、八個分組雙欄） |
| 秘密欄位「更換」 | config | ✅ | `GET /settings/api/config` 回傳末四碼提示與遮罩值，前端鎖定並提供更換輸入 |
| 個人帳號登入 | `user-client/status、start、code、password` | ✅ | 收件匣規則先讀後改列，點擊展開登入步驟 |
| 白名單、從最近對話挑選 | `GET /settings/api/inbox/recent-dialogs`；白名單在 config | ✅ | 獨立分組（`whitelist`），含私訊／群組分頁與最近對話挑選 |
| 模型（每 profile、搜尋、刷新、即時勾選） | `GET /api/models?profile=`、`PUT /api/models/toggle` | ✅ | profile 分頁（搜尋、顯示全部、刷新、勾選即時生效反饋） |
| Agent 列表與編輯 | 在 config 內（`agents`、`providers` 表） | ✅ | 可搜尋、可展開清單，支援啟用／停用切換與刪除確認（含改為停用） |
| 允許的聊天清單 | 在 config 內（`chat.allowed` 表） | ✅ | 可收合摘要列、展開編輯、刪除確認 |
| 日誌每 3 秒更新 | `GET /api/logs` | ✅ | |

## 4. 收件匣

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 待確認候選列表 | `GET /api/inbox`（候選＋建議＋過期判定、pending_count） | ✅ | 完成（`console-inbox`） |
| 加入待辦（含處理中狀態）、略過、復原略過 | `POST /api/inbox/candidates/{id}/accept`、`/dismiss`、`/restore` | ✅ | 完成（`console-inbox`） |
| 建議列表與詳情（摘要、事實、下一步、待釐清問題、草稿） | `GET /api/inbox`、`POST /api/inbox/advice/{id}/dismiss`、`/restore` | ✅ | 完成（`console-inbox`） |
| 已過期（未處理滿 7 天） | `GET /api/inbox` 標記 `expired`，不計入 `pending_count` | ✅ | 完成（原生 details 收合） |
| 建議討論面板（與 Telegram 同一串） | 前端討論面板、輸入法安全送出、草稿提議差異與採用／保留、已回答標示 | ✅ | 完成（`inbox-advice-thread-console`） |

## 5. 排程

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 控制台排程頁面（清單篩選、白話規則、詳情先讀後改、模型跟隨、暫停／恢復／刪除、網址 section） | 前端雙欄版面（`console-schedules`） | ✅ | 網頁頁面已完成 |
| 列表、依狀態篩選 | `GET /api/schedules?status=` | ✅ | `status` 支援 active（未暫停）／paused／failed（上次失敗，不含暫停）／done／all；回傳 `paused_at`、`last_run_at`、`last_result`、`last_error` |
| 詳情與編輯（標題、類型、聊天、話題、Prompt、Agent、模型） | `GET/PUT /api/schedules/{id}` | ✅ | 專案欄位是否可改要確認（PUT 目前無 project） |
| 模型跟隨 Agent | `agent_type`、`agent_model` | ✅ | 「跟隨 Agent」= `agent_model` 為 NULL |
| 暫停／恢復 | `paused_at` 欄位；`POST /api/schedules/{id}/pause`、`/resume`；MCP `schedule_pause`、`schedule_resume` | ✅ | 暫停不觸發也不進行事曆；恢復從現在往後算、不補跑；一次性排程時間已過須先改時間 |
| 刪除 | `DELETE /api/schedules/{id}` | ✅ | 真的刪除；大腦的 `schedule_remove` 仍標成已結束 |
| 上次執行時間與失敗原因 | `last_run_at`、`last_result`（ok／failed／skipped）、`last_error`（截 500 字） | ✅ | 排程器每次觸發與手動執行後寫入，只保留最近一次；寫入失敗只記 log |
| 網頁新增（一句話交給大腦整理→確認→建立） | `POST /api/schedules/draft`、`POST /api/schedules/preview`、`POST /api/schedules` | ✅ | 句子整理、可編輯確認、共用建立驗證與新排程選定已完成 |
| 網頁修改排程時間與重複規則 | `PUT /api/schedules/{id}`（接受 `cron`、`is_recurring`） | ✅ | 詳情頁支援修改時間與重複規則 |

## 6. 情境（原「資料」）

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 全域／聊天記憶 | `memories`：`chat_id` NULL＝全域，有值＝綁定聊天（＋thread）；可為空的 `title`（≤60 字）、`tag`（≤30 字）、`expires_at`（台灣日期 `YYYY-MM-DD`，含當天）、`source_advice_id`（來源建議，無外鍵） | ✅ | |
| 專案記憶 | memories 沒有 project_id | ✅ | 決定：暫不需要；專案頁只顯示設定＋對話紀錄，不顯示記憶區塊 |
| 記憶 CRUD | `GET/POST /api/memories`、`PUT/DELETE /api/memories/{id}` | ✅ | |
| 依情境篩選 | 前端可用 chat_id 分組 | ✅ | 聊天名稱取自設定 `chat.allowed` 的標籤，沒有標籤時顯示 Chat ID |
| 專案 CRUD、啟用、可寫、別名 | `/api/projects`（projects 表有 aliases、enabled、writable） | ✅ | PUT 允許改 writable；網頁開啟可寫前必須經確認框（名稱與路徑），關閉不需確認；PUT 需帶完整欄位 |
| 對話紀錄（唯讀） | `GET /api/sessions`（SessionSummary 含 project_name、summary、updated_at） | ✅ | |

## 7. 首次設定

| 需求 | 現況 | 標記 | 備註 |
|---|---|---|---|
| 儲存 token、啟動 | config PUT、apply | ✅ | |
| 首次啟動：向 Telegram 確認通過才存設定並啟動 | `POST /settings/api/setup/start`（僅設定模式；欄位錯誤回 400，被拒回 `ok:false` 與原因，都不寫入） | ✅ | 成功回傳實際使用的 `mcp_port` |
| 偵測最近傳訊給 bot 的對話，自動填管理員與群組 ID | `POST /settings/api/setup/detect`（僅設定模式，執行中回 409；`getMe`＋不帶 offset 的 `getUpdates`） | ✅ | 回傳去重、排除 channel、新到舊的對話清單；token 不進回應與 log；群組留空時以管理員 ID 為主場 |
| token 格式檢查 | 前端 | ✅ | 可另加 getMe 驗證 |

## 建議的 Spectra 變更順序

1. **console-shell**：外觀 tokens、頂部導覽、全站狀態、右下版本標籤、雙欄版型元件（✅ 為主，含「已儲存待套用」旗標 🟡）
2. **console-overview-calendar**：總覽＋行事曆＋快速新增（✅）
3. **console-settings-readfirst**：設定改為先讀後改、分組雙欄、秘密欄位遮罩（✅）
4. **console-context-page**：情境頁（專案記憶不做；網頁可寫需確認框）
5. **console-setup-detect**：首次設定＋偵測接口（✅）
6. **inbox-http-api**（✅ 後端完成）＋**console-inbox**（✅ 頁面完成）
7. **schedule-lifecycle**：暫停、刪除、上次執行／失敗（✅），再做 **console-schedules**（✅）
8. 之後：**schedule-nl-create**、**inbox-advice-thread**（🔴）

每個變更：`spectra-propose`（引用 `console.md` 與對應 mockup）→ `spectra-apply` → `restart-telebrain` → 1440／1024／390 檢查 → `spectra-verify` → `spectra-archive`。
