## Context

`src/settings/page.html` 是單檔控制台，內含 CSS、HTML 與 JS，由 Rust 執行檔內嵌提供，瀏覽器與桌面視窗共用。目前左側 8 項工具平鋪，`/` 預設進狀態頁，儲存與套用只存在於設定工具自己的頁首，全域沒有 bot 或大腦資訊。

操作者已決定把控制台改成每天打開的個人總覽，分四批交付：外殼（本變更）、待辦與月曆、收件匣、既有頁面整理。視覺沿用 `.impeccable/surfaces/src-settings-page-html.md` 記錄的無印目錄方向。

大腦可由 Telegram 的 `/agent` 在執行中切換，切換結果寫入 `sessions.agent`，因此設定值不等於實際值。`sessions` 沒有模型欄位；模型由 agent 名稱解析，規則見 `Brain::resolve_agent`。

## Goals / Non-Goals

**Goals:**

- 建立可容納後續批次的外殼：導覽、頂部列、常駐狀態區與網址狀態。
- 總覽成為 `/` 預設頁，首次未設定時仍進簡易設定。
- 頂部列顯示主場 session 實際使用的大腦。
- 舊網址全部仍可開啟，桌面與系統匣不需修改。

**Non-Goals:**

- 總覽的今日清單、迷你月曆、行事曆工具：第 2 批。
- 收件匣工具與待處理數量：第 3 批。
- 模型頁精簡、首次流程說明、文案、視覺收尾：第 4 批。
- 網頁聊天、外部待辦同步、從頂部列切換大腦。
- 刪除範本的 HTTP API 或後端資料。

## Decisions

### 導覽項目隨內容上線

本批導覽為總覽、排程、資料、設定。行事曆與收件匣隨第 2、3 批加入。替代方案是先放 6 項並顯示「即將推出」，但 PRODUCT.md 要求只呈現實際存在的功能，因此不採用。

### 工具與子分頁由 view 與 section 表示

標準網址為 `?view=<overview|schedule|data|settings>`，資料與設定可加 `&section=<name>`。切換工具或子分頁時以 `history.replaceState` 更新網址，重新整理後回到同一位置。替代方案是維持每頁一個 `view` 值，但子分頁仍無法表達。

### 舊 view 值在載入時轉換為新位置

| 舊值 | 新位置 |
| --- | --- |
| `status` | `view=overview` |
| `logs` | `view=settings&section=logs` |
| `memory` | `view=data&section=memory` |
| `project` | `view=data&section=project` |
| `session` | `view=data&section=session` |
| `template` | `view=schedule` |

未知 `view` 依沒有 `view` 處理，未知 `section` 回到該工具的預設子分頁。`src/main.rs` 的 `app_shell_url` 與重新連線連結因此不需修改。

### 路徑與預設工具

`/` 沒有 `view` 時進總覽；`/settings` 沒有 `view` 時維持進設定工具。已存設定不存在（`source === 'template'`）且解析結果為總覽時，改進設定工具的簡易模式。明確指定其他工具的網址維持原目標。

### 大腦資訊由新 API 提供

新增 `GET /api/brain`，放在與 `/api/status` 相同的 same-origin 保護下。取值順序：從 `app_settings` 讀主場群組、話題與大腦欄位，依 `hello_destination()` 的鍵值規則得到主場鍵；此唯讀路徑不經完整設定驗證，讓已停用 agent 的主場 session 仍可顯示，查 `Store::get_session`，有紀錄用 `sessions.agent`，否則用設定的 `brain.agent`。模型依 `load_enabled_agent` 取該 agent 的模型；查無或已停用且名稱等於 `brain.agent` 時用 `brain.model`，其他情況為 null。替代方案是擴充 `/api/status`，但該回應的欄位與範例已由 `desktop-app-shell` 固定，且需要資料庫讀取，所以分開。

### 常駐狀態與大腦共用同一輪詢

外殼層用 `POLL_MS`（3 秒）輪詢 `/api/status` 與 `/api/brain`，此計時器不受切換工具影響。工具專屬輪詢仍由 `stopPolls` 管理。總覽可重用外殼層最近一次狀態，不另開計時器。

大腦設定分頁以唯讀「目前使用」顯示同一份 agent／model 快照；原 `brain.agent` 欄位改名「預設 Agent」，保留儲存契約。輪詢成功、失敗與恢復都同步更新頂部與唯讀狀態，不修改表單、儲存基準或未儲存編輯。預設 Agent 在尚無 session 紀錄時使用，Telegram `/agent` 不修改該預設值。

### 儲存與套用移到頂部列

保留 `#save`、`#apply`、`#settings-state` 的 id 與行為，只移動位置，放進頂部列的頁面動作區，僅設定工具顯示。頂部列與常駐狀態區位於 `[data-tool-panel]` 之外，排程抽屜開啟時必須一併設為 `inert`。

### 日誌作為設定子分頁

日誌面板移入設定的 `.main-body`，以 `data-section-panel="logs"` 顯示，並帶 `data-advanced`。進入此分頁時開始輪詢 `/api/logs`，離開時停止。

### 窄視窗的狀態與導覽

寬度 640px 以下，導覽維持頂部橫向捲動；常駐狀態區改為導覽下方一行，大腦指示留在頂部列。

## Implementation Contract

**Behavior**

- 打開 `/` 看到總覽：運行模式、版本、已運行時間，設定模式時顯示原因。
- 左側導覽依序為總覽、排程、資料、設定；各頁都看得到 bot 狀態與大腦。
- 資料工具的子分頁依序為記憶、專案、對話紀錄，預設記憶。
- 設定子分頁依序為聊天、收件匣規則、大腦、Agent、模型、系統、日誌。
- 點大腦指示後到設定的大腦子分頁。
- 範本頁與文案入口不再出現；排程頁改為說明新增排程要在 Telegram 告訴大腦。

**Interface**

`GET /api/brain` 回應：

```json
{"ok": true, "agent": "claude-code", "model": "opus", "source": "session"}
```

`source` 為 `session` 或 `config`。模型未設定時 `model` 為 null。`store` 不存在（設定模式）時回 `{"ok": true, "agent": null, "model": null, "source": null}`，HTTP 200。讀取設定或資料庫失敗時回 HTTP 500 與 `{"ok": false, "error": "<訊息>"}`。

**Failure modes**

- `/api/status` 失敗：常駐狀態區顯示「無法連線」，頁面其他內容維持，下一輪恢復後自動更新。
- `/api/brain` 失敗或 `agent` 為 null：大腦指示顯示「大腦未就緒」，仍可點擊。
- `model` 為 null：顯示「預設模型」。

**Acceptance criteria**

- `cargo test --lib settings::` 通過，包含 `/api/brain` 的 session、config、setup 三種情況。
- 瀏覽器在 1440、1024、390px 確認導覽、狀態區、大腦指示、儲存與套用都可及。
- 舊網址對照表每一列都實際開啟確認。
- 尚無設定時開 `/` 進簡易設定；簡易模式行為不變。

**Scope boundaries**

- 範圍內：`src/settings/page.html`、`src/settings/handlers.rs`、`src/settings/tests.rs`。
- 範圍外：`src/main.rs`、`src/tray/mod.rs`、範本後端、資料庫 schema、其他頁面的欄位與內容重排。

## Risks / Trade-offs

- [網頁失去新增排程入口] 範本是目前網頁唯一的新增排程途徑，移除後只能由 Telegram 新增 → 排程頁明確說明；若之後需要，另開提案做新增表單。
- [`tests.rs` 大量綁定頁面字串] 導覽順序與範本相關斷言必須改寫 → 在同一任務內更新，每批完成時測試維持通過。
- [輪詢增加資料庫讀取] `/api/brain` 每 3 秒讀一次設定與 session，使用者僅一人且為本機 → 可接受；3 秒為現有 `POLL_MS`，額外負載未量測，可用瀏覽器 Network 面板觀察回應時間確認。
- [頂部列改變設定頁版面] 置頂凍結依賴 shell 鎖高與 `.main-body` 捲動 → 驗收時確認長頁捲動時頂部列不動。
