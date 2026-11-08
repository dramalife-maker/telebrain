## Context

設定頁已改為先讀後改（`console-settings-readfirst`，commit `a1059a1`）：`readfirst.js` 為單值欄位加上唯讀顯示，`settingsChanges()` 計算未儲存項目，儲存列一次存全部，左欄有分組摘要與搜尋。集合類區塊仍是舊版：

- 允許的聊天：`chat.js` 的 `addAllowedRow()`、`collectAllowed()`，每列 5 個欄位直接展開。
- 收件匣白名單：`inbox.js` 的 `addWhitelistRow()`、`collectWhitelist()`、`fillWhitelist()`、`refreshInboxDialogs()`，放在收件匣規則分區內。最近對話 API 回傳 `chat_id`、`title`、`is_group`。
- Agent：`agents.js` 的 `addAgentRow()`、`collectAgents()`，欄位有名稱、profile、模型、effort、啟用、擅長（`good_at`）。
- 模型：`models.js` 每個 profile 一張卡片，`claude-code` 自動載入快取，其他 profile 要按刷新才抓；勾選呼叫 `PUT /api/models/toggle`。已知 profile：`claude-code`、`cursor`、`kiro`、`codex`、`agy`。
- 個人帳號：`inbox.js` 的 `refreshUserClientStatus()` 與 `uc-start`、`uc-code`、`uc-password` 步驟。

`collect()` 依這些區塊的 DOM 組出設定。Agent 表的變更在下次開啟工作階段時生效，不需重啟（見 `settings-web-ui` 的 apply 需求），但仍經由整份設定儲存。

## Design Source

- 來源：`docs/design/mockups/ComboSettings.dc.html`（2026-11-07 匯出），規則見 `docs/design/console.md` 第 1、2、4、5 節
- 快取：`.spectra/design-cache/console-settings-collections/`

| 項目 | 值 |
|---|---|
| 集合外框 | 底 `#FFFFFF`，框 `#E4E4E7`，圓角 10px；白名單與最近對話 `max-height: 420px`，Agent `max-height: 560px`、`max-width: 880px`，內部捲動 |
| 搜尋列 | `padding: 12px 14px`，下框 `#E4E4E7`，`gap: 8px`；輸入 13px、`padding: 7px 10px`、框 `#D4D4D8`、圓角 6px |
| 主要按鈕（新增 agent） | 13px，`padding: 7px 14px`，底 `#18181B`，圓角 6px |
| Agent 列 | `grid-template-columns: 120px 1fr 1fr 56px`，`gap: 12px`，`padding: 12px 16px`，下框 `#F4F4F5`；profile 與模型用等寬字型 13px |
| 白名單列 | `padding: 11px 14px`，`gap: 12px`，下框 `#F4F4F5`；名稱單行省略，ID 用次要文字 |
| 白名單雙欄 | 各欄 `flex: 1 1 300px`，`gap: 10px`；欄標題 14px／600，`padding: 9px 0` |
| 列內小按鈕 | 13px，`padding: 4px 10px`，框 `#E4E4E7`，圓角 6px；刪除類字 `#B42318` |
| 分頁 | 選取時下框 2px `#18181B`，字 500 |

顏色必須用 `tokens.css` 的 token。

## Goals / Non-Goals

**Goals:**

- 集合類區塊與先讀後改的單值欄位風格一致
- 清單長時仍可搜尋、內部捲動，頁面不無限拉長
- 刪除前寫出項目名稱並可取消
- 儲存、驗證、未儲存計數、跨分頁通知行為不變

**Non-Goals:**

- 不改 API、資料表或設定欄位
- 首次設定簡易模式維持現狀
- 手機版「點進去／返回」仍未設計（`console.md` 第 6 節）

## Decisions

### 允許的聊天在聊天分組內以清單呈現

設計稿只畫了「管理允許的聊天（3）→」入口，沒有子頁內容。本變更把清單直接放在聊天分組的單值欄位下方，不另開子頁，避免新增沒有設計的導覽層級。每列收合時顯示「名稱 · Chat ID · N 位使用者 · 話題摘要」，點「編輯」展開既有的 5 個欄位；新增列直接展開。允許清單為空時維持既有行為：顯示一列空白的展開列。

替代方案：照設計稿做子頁。要新增 URL 分區與返回操作，而子頁版面沒有設計。

### 收件匣白名單成為獨立分組

新增分組 `whitelist`，標籤「收件匣白名單」，在左欄收件匣規則之下縮排顯示，URL `section=whitelist`。內容依設計稿：左欄私訊／群組分頁（顯示數量）與白名單列，右欄「從最近對話挑選」只列出目前分頁類型、尚未加入的對話。加入後標「新加入」。個人帳號未連線時，右欄顯示既有提示。收件匣規則分組放「管理白名單 →」入口。

白名單的 DOM 仍由 `collectWhitelist()`、`fillWhitelist()` 讀寫，只搬位置與改外觀。

### Agent 清單可搜尋、展開

清單外框內有搜尋與「＋ 新增 agent」。每列為按鈕，`aria-expanded` 表示展開狀態；展開顯示 profile、模型、effort、擅長，以及「編輯」「停用／啟用」「刪除…」。「編輯」在展開區內顯示既有欄位；「停用／啟用」直接切換啟用 checkbox；新增 agent 在清單頂端開啟空白編輯區。搜尋比對名稱與擅長。

右欄生效方式改為「◇ 儲存後，下次開啟工作階段生效」，符合 Agent 表的實際行為。

### 模型改為 profile 分頁

`role="tablist"` 依序列出五個 profile，每個分頁標示已啟用數量（已載入時）。分頁內有搜尋、「顯示全部」切換、「刷新目錄」與「<profile> 已啟用 N / M」。預設只列已啟用的模型；「顯示全部」或有搜尋字時列出全部，停用的模型標示為停用。勾選即時呼叫既有 API，成功後該列顯示「已生效」約 1.6 秒，失敗還原並顯示錯誤。

載入規則沿用既有需求：`claude-code` 開啟模型分組時自動載入快取，其他 profile 要按「刷新目錄」才抓。

### 個人帳號以先讀後改列呈現

收件匣規則頂端的「個人帳號」列顯示連線狀態（已連線、需要重新登入、未設定）。按「登入」或「重新登入」展開既有的 api_id、api_hash、手機、驗證碼、2FA 步驟；登入成功或取消後收起。

### 刪除用共用確認框

把套用確認框抽成共用的 `openConfirmDialog({ title, body, confirmLabel, danger, alternative })`，`role="alertdialog"`，焦點進入、Esc 取消並把焦點還給觸發按鈕。刪除 agent 標題寫「刪除 agent『名稱』？」，內文說明儲存後才會真正刪除，並提供「改為停用」。刪除允許的聊天、移除白名單也用同一元件。套用確認框改用此元件，行為不變。

`data/memory.js`、`data/projects.js` 等其他頁面的原生 `confirm` 不在本變更範圍。

## Implementation Contract

**行為**

| 動作 | 結果 |
|---|---|
| 展開 Agent 列後按「停用」 | 該列狀態變停用，標未儲存，儲存列計數加 1 |
| 按「刪除…」後取消 | 列仍存在，沒有未儲存變更 |
| 按「刪除…」後確認 | 列移除並標未儲存，儲存後才寫入 |
| 白名單從最近對話加入 | 出現在目前分頁並標「新加入」，最近對話清單移除該項 |
| 模型勾選成功 | 立即生效並顯示「已生效」，不影響儲存列 |
| 搜尋 Agent「審查」 | 只顯示名稱或擅長含「審查」的列 |

**失敗模式**

- 最近對話載入失敗或未連線：右欄顯示既有提示，白名單仍可移除。
- 模型勾選或刷新失敗：沿用既有規則，還原或保留舊清單並顯示錯誤。

**驗收**

- `cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs`
- 真實後端 1440／1024／390 檢查各集合分組，只做展開、搜尋、取消，不儲存、不套用、不勾選正式模型

**範圍**

- 包含：上述五個區塊、共用確認框、對應測試與文件。
- 不包含：Non-Goals；其他頁面的原生 `confirm`。

## Risks / Trade-offs

- [搬動白名單 DOM 後 `collect()` 漏收] → 既有儲存 payload 測試必須維持通過
- [收合的列內有驗證錯誤時看不到] → 驗證錯誤所在的列自動展開
- [模型分頁切換時重複請求] → 每個 profile 只在首次開啟或刷新時請求
- [與設計稿不同，允許的聊天沒有子頁] → 記錄於 Decisions，之後若有子頁設計再調整
