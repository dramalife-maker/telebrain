## Context

設定頁在 `#view-settings`，左欄 `nav.side` 列出 7 個分組（聊天、收件匣規則、大腦、Agent、模型、系統、日誌），右欄每組是 `.row` 表單。`collect()` 依各輸入元素的 `id`（`f-<欄位>`）組出整份設定，`fillForm()` 反向填回；`settingsDirty()` 比對 `collect()` 與上次儲存的快照。頁面操作列（`.page-actions`）放「儲存」「套用並重啟」與 `#settings-state` 文字，套用用瀏覽器原生 `confirm`。

`GET /settings/api/config` 回傳 `config.masked()`：Bot token、MCP token、`user_client_api_hash`、`todo_mcp_token` 換成 `SECRET_MASK`。`PUT` 收到遮罩值時保留原值。

首次設定（`source` 為 `template`）走簡易模式，只顯示必要欄位。

後端只有整份設定一次存的 API，待套用狀態只有布林 `settings_pending_apply`。

## Design Source

- 來源：Design 畫布定案畫板，2026-11-07 匯出至 `docs/design/mockups/ComboSettings.dc.html`；規則見 `docs/design/console.md` 第 2～4 節
- 快取：`.spectra/design-cache/console-settings-readfirst/`（`ComboSettings.dc.html`、`MobileSettings.dc.html`、`console.md`）

| 項目 | 值 |
|---|---|
| 分組按鈕 | `padding: 11px 20px 11px 17px`，左框 3px（選取 `#2449D8`），選取底 `#EEF2FF`，`gap: 3px` |
| 分組標記 | 11px／500，`padding: 1px 6px`，圓角 4px；未儲存 `#FFEDD5`／`#7C2D12`，待套用 `#FEF3C7`／`#713F12` |
| 分組摘要 | 12px，`#52525B`，單行省略 |
| 分組標題 | 12px／600，`#52525B`，`letter-spacing: 0.04em`，`padding: 14px 20px 4px` |
| 右欄 | `padding: 24px 32px 32px`，`gap: 16px`；標題 22px／600；生效方式 12px |
| 設定列 | 下框 `#F4F4F5`，`padding: 14px 18px`，`gap: 10px`；名稱寬 160px、`#3F3F46`；值區 `flex: 1`、`min-width: 160px`、可換行 |
| 列內按鈕 | 13px，`padding: 4px 10px`，框 `#E4E4E7`，圓角 6px；「更換」字 `#B42318` |
| 說明與編輯區 | 對齊值區，`margin-left: 176px`；說明 12px `#52525B` |
| 列內未儲存標記 | 11px，`#FFEDD5`／`#7C2D12`，`padding: 1px 6px`，圓角 4px |
| 儲存列 | 底 `#FFEDD5`、字 `#7C2D12`，圓角 8px，`padding: 12px 16px`，`max-width: 820px`；「捨棄」框 `#D6B49A`，「儲存」底 `#18181B` |
| 待套用提示 | `margin: 12px`，`padding: 12px 14px`，圓角 8px，底 `#FEF3C7`、字 `#713F12`，13px；按鈕底 `#713F12` |
| 套用確認框 | `max-width: 460px`，圓角 12px，`padding: 22px 24px`，`gap: 12px`，標題 17px |

顏色必須用 `tokens.css` 的 token，缺的語意 token 先補在 `tokens.css`。

## Goals / Non-Goals

**Goals:**

- 單值欄位預設只讀，修改要明確操作
- 每組看得出目前值、是否有未儲存或待套用
- 秘密欄位不會被誤改，看得出目前是哪一組
- 既有的儲存、套用、驗證錯誤、跨分頁通知、首次設定行為不變

**Non-Goals:**

- 首次設定的簡易模式維持現有表單，留給 `console-setup-detect`
- 不改設定欄位本身、驗證規則或 API 的寫入行為

下列設計元素本變更不做，已指定後續變更：

| 元素 | 後續變更 |
|---|---|
| 「允許的聊天」子頁 | `console-settings-collections` |
| 收件匣白名單雙欄與最近對話挑選 | `console-settings-collections` |
| Agent 可展開列表、搜尋、新增 | `console-settings-collections` |
| 模型 profile 分頁與搜尋 | `console-settings-collections` |
| user-client 登入流程的版面 | `console-settings-collections` |

這些區塊本次保留現有編輯介面，放在新的右欄內。

## Decisions

### 先讀後改沿用既有輸入元素

每個單值 `.row` 保留原本的輸入元素與 `id`，`collect()`、`fillForm()` 不改。新增唯讀顯示與「修改」按鈕；預設隱藏輸入元素，按「修改」顯示輸入並聚焦，「取消」還原成按下修改前的值，「確定」收起輸入、更新唯讀顯示。值只寫回輸入元素，所以未儲存狀態與既有的 `settingsDirty()` 一致。

checkbox 與 select 也走同樣流程；唯讀顯示用中文文字（例如「開啟」「關閉」、選項標籤）。開場 Briefing 這類長文字，唯讀顯示前三行並可展開。

替代方案：另建資料模型再同步到表單。要改寫 `collect()`，風險較高，對後續集合類頁面也沒有好處。

### 未儲存數量以欄位計算

`settingsDirty()` 之外新增 `settingsChanges()`，比對已儲存快照與 `collect()`，回傳變更的欄位路徑。儲存列的 N 是變更路徑數；整個集合（例如允許的聊天）有變動算 1 項。每個分組依它負責的路徑前綴判斷是否顯示「未儲存」。

### 儲存列一次存全部

儲存列顯示在右欄底部，文案「N 項未儲存。儲存後還要「套用並重啟」才生效。」，「儲存」呼叫既有的 `runSettingsAction(false)`，「捨棄」重新填回已儲存的設定並關閉所有編輯中的列。`#save` 與 `#apply` 的 id 移到新按鈕上，既有測試與 `inert` 處理沿用。

### 待套用分組只在本分頁記錄

儲存成功時，把這次有變更的分組記在記憶體。待套用提示在 `settings_pending_apply` 為 true 時顯示：本分頁有記錄就列出分組名稱，否則只寫「已儲存的變更要重啟才會生效」。套用成功後清除記錄。

替代方案：後端記錄待套用分組。要改設定儲存與狀態 API，不值得。

### 套用確認框取代原生 confirm

`role="alertdialog"` 的確認框，焦點進入、Esc 關閉並把焦點還給觸發按鈕。內文依實際行為：「套用後 bot 會重新啟動，約需數秒；期間 Telegram 的新訊息會在啟動後處理，進行中的工作最多等待 60 秒後中斷。」有分組記錄時加上「會套用：…」。不使用設計稿「進行中的 agent 工作不受影響」的說法，因為收工時會等待後中斷。

套用前若有未儲存編輯，維持既有行為：先儲存再套用。

### 秘密欄位提示由後端提供

`Config` 新增 `secret_hints()`，對非空的 `chat.token`、`inbox.user_client_api_hash`、`inbox.todo_mcp_token` 回傳最後 4 個字元，空值回傳 null；字串少於 8 個字元時也回傳 null。`GET /settings/api/config` 在 `source` 為 `store` 時回傳 `secret_hints`，`template` 時三者皆 null。`mcp.token` 不回傳。

前端唯讀顯示 `••••<末四碼> · 已鎖定`；無提示時顯示「未設定」。「更換」展開 password 輸入；確定後顯示「新值（待儲存）」；取消則保持遮罩值，送出時沿用 `SECRET_MASK` 保留原值。

### 分組清單與搜尋

左欄依序：標題「設定」、搜尋框、分組標題與分組。分組標題：Telegram（聊天、收件匣規則）、大腦與 Agent（大腦、Agent、模型）、系統（系統、日誌）。

每組摘要依目前值產生，例如聊天「主場 -100… · 3 個聊天」、系統「MCP 127.0.0.1:8766 · Asia/Taipei」。日誌摘要「每 3 秒更新」。

搜尋比對分組名稱與欄位名稱，不分大小寫；只顯示有命中的分組，選取後命中的列加上強調。清空搜尋恢復全部。

右欄標題旁顯示生效方式：模型為「● 勾選即時生效，不用儲存」，日誌為「每 3 秒更新」，其餘為「◇ 儲存並重啟後生效」。

## Implementation Contract

**行為**

| 動作 | 結果 |
|---|---|
| 按「修改」改值後按「確定」 | 唯讀顯示新值並標「未儲存」，儲存列出現，分組標「未儲存」 |
| 按「取消」 | 值回到按修改前，若無其他變更則儲存列消失 |
| 按「捨棄」 | 全部欄位回到已儲存值，所有編輯中的列收起 |
| 按「儲存」成功 | 儲存列消失，分組標「待套用」，左欄出現待套用提示 |
| 驗證失敗 | 錯誤顯示在欄位下方，該列自動展開為編輯狀態，輸入保留 |
| 按「套用並重啟…」 | 出現確認框，確認後走既有套用流程 |

**介面**

```json
GET /settings/api/config
{ "ok": true, "source": "store", "notice": null, "config": { "...": "不變" },
  "defaults": { "...": "不變" },
  "secret_hints": { "chat.token": "a1B2", "inbox.user_client_api_hash": null, "inbox.todo_mcp_token": null } }
```

**失敗模式**

- 載入設定失敗：維持既有的錯誤顯示，分組清單不顯示摘要。
- 儲存或套用失敗：維持既有錯誤訊息，編輯內容保留。

**驗收**

- `cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs`
- 真實後端 1440／1024／390 檢查設定頁各分組，並確認首次設定簡易模式不變

**範圍**

- 包含：聊天、收件匣規則、大腦、系統的單值欄位；分組清單、搜尋、儲存列、待套用提示、確認框；`secret_hints`。
- 不包含：Non-Goals 列出的項目。

## Risks / Trade-offs

- [隱藏輸入元素後，驗證錯誤指向看不到的欄位] → 錯誤出現時自動展開該列
- [跨分頁儲存通知在編輯中觸發] → 沿用既有的衝突提示，不自動覆寫編輯中的值
- [末四碼讓秘密資訊外露一部分] → 只露 4 個字元、少於 8 個字元不顯示，完整值不送到瀏覽器
- [集合類區塊與新列並存，畫面風格不一致] → 由 `console-settings-collections` 處理
- [既有測試大量依賴輸入元素直接可見] → 測試改為先按「修改」，以 `id` 操作的斷言不變
