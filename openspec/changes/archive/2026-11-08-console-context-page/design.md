## Context

「資料」工具（`view=data`）在 `#view-data`，以 `data-data-section` 切換三個分頁：`memory`、`project`、`session`，程式在 `src/static/js/data/`（`nav.js`、`memory.js`、`projects.js`、`sessions.js`）。左欄已是 `list-detail` 雙欄版型。

可用的 API（都已存在，不需修改）：

- 記憶：`GET/POST /api/memories`、`PUT/DELETE /api/memories/{id}`。`chat_id` 為 NULL 是全域記憶，有值是綁定聊天（可帶 thread）；回應已含聊天標籤（`settings-web-ui`「Desktop memory list shows the chat label when known」）。
- 專案：`GET/POST /api/projects`、`PUT/DELETE /api/projects/{id}`，PUT 接受 `name`、`path`、`writable`、`enabled`、`description`、`aliases`、`system_prompt`。現有前端已能在網頁切換可寫（`projects.js` 的可寫 checkbox）。
- 對話紀錄：`GET /api/sessions`，每筆含 `chat_id`、`thread_id`、`agent`、`project_name`、`summary`、`updated_at`。

`writable` 同時決定 agent 能否改檔與執行指令（`schema.sql` 註解 D11）。大腦提議的專案一律唯讀；人可以經由 `/project writable` 或桌面專案工具開啟。

聊天名稱來源：設定中 `chat.allowed` 的標籤（設定頁已載入），沒有標籤時顯示 Chat ID。

本變更與設定頁變更共用 `src/static/index.html`、`src/static/css/pages.css`、`scripts/test-control-panel.cjs`，不能與它們同時實作。

## Design Source

- 來源：`docs/design/mockups/ComboData.dc.html`（2026-11-07 匯出），規則見 `docs/design/console.md` 第 2、3、5 節
- 快取：`.spectra/design-cache/console-context-page/`

| 項目 | 值 |
|---|---|
| 左欄 | `flex: 1 1 260px`，`max-width: 300px`，底 `#EFEFEC`，右框 `#E4E4E7`；頂部 `padding: 18px 16px 10px`，標題 18px／600 |
| 情境項目 | `padding: 8px 10px`，圓角 6px，`gap: 8px`，名稱單行省略；標記 12px（設計稿 11px 依最小字級改為 12px），`padding: 0 5px`，圓角 4px |
| 右欄 | `flex: 999 1 600px`，`padding: 24px 32px 80px`，`gap: 24px`，內容 `max-width: 920px` |
| 區塊標題 | 14px／600；「● 立即生效」12px `#166534`；「唯讀」次要文字 |
| 啟用列 | `padding: 12px 16px`，底 `#FFFFFF`，框 `#E4E4E7`，圓角 10px；checkbox 16px |
| 對話紀錄表格 | 13px，`min-width: 760px`，摘要欄 40%，容器 `overflow-x: auto` |

顏色必須用 `tokens.css` 的 token；可寫區塊用 `console.md` 的風險權限色（底 `#FFF7ED`、邊 `#FDBA74`、字 `#9A3412`），若無對應 token 先補在 `tokens.css`。

## Goals / Non-Goals

**Goals:**

- 依情境找記憶、設定與對話紀錄，不必在分頁間切換
- 開啟可寫前清楚說明風險
- 既有記憶、專案的新增、修改、刪除行為不變

**Non-Goals:**

- 專案記憶：使用者決定暫不需要，不加 `project_id`，專案頁不顯示記憶區塊
- 不改 API、資料表或大腦注入記憶的規則
- 對話紀錄維持唯讀
- 手機版「點進去／返回」仍未設計（`console.md` 第 6 節）

## Decisions

### 情境以 URL 分區值表示

`view=data` 不變，`section` 改為情境值：`memories`（所有記憶，預設）、`sessions`（所有對話紀錄）、`global`、`project-<id>`、`chat-<chat_id>`。舊值 `memory` 對應 `memories`、`session` 對應 `sessions`、`project` 對應第一個專案（沒有專案時對應 `memories`）。找不到的專案或聊天退回 `memories`。

替代方案：新增 `ctx` 參數。會讓 URL 規則多一套，現有的 `section` 已足夠。

### 聊天清單來源

聊天項目為「允許的聊天」與「有記憶或對話紀錄的聊天」的聯集，依名稱排序；名稱用允許聊天的標籤，否則用 Chat ID。每項附一行摘要（例如「3 則記憶 · 5 段對話」）。

### 專案設定立即生效

專案設定的每個變更（啟用、可寫、路徑、別名、說明、系統提示）直接呼叫 `PUT /api/projects/{id}`，成功後提示「已生效」，失敗保留輸入並顯示錯誤。不進入設定頁的儲存列。

路徑、別名、說明、系統提示用先讀後改：顯示目前值與「修改」，展開後「取消」或「儲存」。別名以逗號分隔編輯。

### 可寫開啟前確認

可寫區塊以風險權限色呈現，說明「開啟後，agent 可以在這個資料夾裡新增、修改、刪除檔案，也能執行指令。只對你信任且有版本控制的專案開啟。」開啟時跳出確認框，標題「允許 agent 修改『名稱』？」，內文寫出專案路徑；確認後才送出。關閉可寫直接送出，不需確認。

確認框使用設定頁的共用確認框元件；若該元件尚未存在（設定頁集合變更未完成），在本變更內建立相同介面的 `openConfirmDialog()`。

### 記憶依情境顯示與新增

全域情境顯示 `chat_id` 為 NULL 的記憶；聊天情境顯示該 `chat_id` 的記憶（含所有 thread，thread 記憶標示 thread）。「＋ 新增記憶到這裡」的範圍是目前情境；在總覽「所有記憶」新增時，維持既有的範圍選擇。總覽的每則記憶顯示所屬情境，點擊跳到該情境。

記憶以先讀後改呈現：顯示內容與「編輯」「刪除…」，編輯展開文字框。

### 對話紀錄依情境篩選

專案情境顯示 `project_name` 等於該專案名稱的對話紀錄；聊天情境顯示該 `chat_id` 的對話紀錄；總覽顯示全部。表格欄位：Chat、Thread、Agent、專案、摘要、更新時間；時間以使用者時區顯示。

## Implementation Contract

**行為**

| 動作 | 結果 |
|---|---|
| 開啟 `/?view=data` | 顯示「所有記憶」 |
| 選某專案 | 顯示專案設定與相關對話紀錄，無記憶區塊 |
| 開啟可寫並確認 | 送出 `writable: true`，左欄該專案標「可寫」 |
| 開啟可寫後取消 | 不送出，狀態不變 |
| 在聊天情境新增記憶 | 送出的記憶 `chat_id` 為該聊天 |
| 開啟 `/?view=memory` | 顯示「所有記憶」 |

**失敗模式**

- API 失敗：保留畫面與輸入，顯示錯誤，可重試。
- 服務未就緒（503）：沿用既有提示。

**驗收**

- `cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs`
- 真實後端 1440／1024／390 檢查各情境，只瀏覽、搜尋、展開與取消，不得新增、修改或刪除正式記憶與專案，不得切換正式專案的可寫或啟用

**範圍**

- 包含：上述情境頁、URL 對應、導覽改名、確認框、測試與文件。
- 不包含：Non-Goals。

## Risks / Trade-offs

- [舊網址書籤失效] → 舊 `section` 值對應到新情境
- [可寫誤開] → 開啟一律確認，確認框寫出路徑
- [聊天很多時左欄過長] → 搜尋與左欄內部捲動
- [與設定頁變更同時改共用檔案] → 等設定頁變更 commit 後才開始實作
