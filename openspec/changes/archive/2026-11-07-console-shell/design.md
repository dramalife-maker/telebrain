## Context

控制台是單一內嵌頁面 `src/settings/page.html`，無前端建置步驟，以 `include_str!` 編進執行檔。目前外殼為左側 `nav.tools`＋側欄底部 `#shell-status`，`.top-bar` 內放大腦標籤與頁面操作。CSS 有多層覆寫（基礎規則之後接 `catalogue theme` 區塊），大多數顏色走 CSS 變數，少數寫死。

「已儲存待套用」目前是前端變數 `pendingApply`，`load()` 時重設為 false，重新整理就遺失。`SettingsState` 在每次 runtime 重建時都重新建立，`supervise` 迴圈才是跨重建存活的範圍。

本變更是 `docs/design/implementation-gap.md` 建議順序的第一個，後續頁面改版都建立在這個外殼上。實作由另一個 agent 以 `/spectra-apply` 進行。

## Design Source

- 來源：Design 畫布定案畫板，2026-11-07 匯出至 `docs/design/mockups/`；規則見 `docs/design/console.md`
- 快取：`.spectra/design-cache/console-shell/`（`ComboOverview.dc.html`、`ComboSettings.dc.html`、`MobileOverview.dc.html`、`console.md`）

| 項目 | 值 |
|---|---|
| 頂部列 | `min-height: 56px`，`padding: 8px 28px`，`gap: 12px 24px`，`flex-wrap: wrap`，底 `#FFFFFF`，下框 `1px solid #E4E4E7` |
| 品牌 | `telebrain`，15px，粗體，`letter-spacing: -0.01em` |
| 導覽項目 | `padding: 7px 12px`，圓角 6px，字 `#3F3F46`；目前頁底 `#18181B`、字 `#FFFFFF` |
| 右側狀態區 | `margin-left: auto`，`gap: 10px`，13px，`flex-wrap: wrap` |
| 狀態點 | 7px 圓點，間距 6px；運行中 `#15803D`、設定模式 `#CA8A04`、無法連線 `#B42318` |
| 設定狀態膠囊 | `padding: 5px 10px`，圓角 6px；待套用 `#FEF3C7`／`#713F12`；未儲存 `#FFEDD5`／`#7C2D12` |
| 大腦標籤 | `padding: 5px 10px`，圓角 6px，`1px solid #E4E4E7`，字 `#18181B` |
| 運行資訊標籤 | 右下固定，`right: 16px`、`bottom: 12px`，12px，字 `#52525B`，底 `rgba(247,247,245,0.92)`，`1px solid #E4E4E7`，圓角 999px，`padding: 4px 10px`，內距 8px |
| 雙欄左欄 | `flex: 1 1 320px`，`max-width: 380px`，底 `#FFFFFF`，右框 `1px solid #E4E4E7` |

外觀 tokens 全表見 `control-console-shell` delta spec 的「Console design tokens」。

## Goals / Non-Goals

**Goals:**

- 頂部導覽、全站狀態、運行資訊標籤、外觀 tokens、雙欄版型全部到位，既有功能行為不變
- 「已儲存待套用」跨重新整理、跨分頁、跨套用失敗都正確
- 1440／1024／390 三種寬度都可操作、無水平溢出

**Non-Goals:**

- 各頁內容改版：總覽桌面、行事曆色條、先讀後改、秘密欄位遮罩、搜尋與清單摘要、狀態按鈕，屬於後續變更
- 全頁載入／失敗狀態、手機版「點進去／返回」：`console.md` 第 6 節列為尚未設計

下列設計元素本變更不做，已指定後續變更：

| 元素 | 後續變更 |
|---|---|
| 導覽「收件匣」與待處理數 | `console-inbox`（依賴 `inbox-http-api`） |
| 導覽「資料」改名「情境」 | `console-context-page` |
| 右下角新增按鈕（取代「新增待辦」） | `console-overview-calendar` |
| 移除總覽內的狀態區塊 | `console-overview-calendar` |

## Decisions

### 待套用旗標存於 supervise 範圍的 AtomicBool

`supervise` 建立一個 `Arc<AtomicBool>`，傳入所有 `SettingsState`（設定模式與完整 runtime 共用）。`PUT /settings/api/config` 成功時設為 true；完整 runtime 就緒（`on_ready`）時清為 false；`GET /api/status` 回報 `settings_pending_apply`。

替代方案：

- 放在 `SettingsState` 自身：套用失敗轉入設定模式會建新 state，旗標遺失。
- 比對 config 版本號或內容：要讀 DB 或為 `Config` 補 `PartialEq`，且每 3 秒輪詢；此處只需要「存過但還沒重建」。
- 存 SQLite：不需要。process 重啟後載入的就是已存設定，本來就沒有待套用。

取捨：儲存內容未變也會標記待套用，與現有前端行為一致。

### 前端待套用狀態以後端為準

`refreshStatus` 成功時以 `settings_pending_apply` 覆寫 `pendingApply`，值有變才呼叫 `updateSettingsState`。`load()` 不再重設 `pendingApply`。請求失敗時保留最後已知值。

### 頂部導覽沿用現有工具識別

`nav.tools`、`data-tool`、`aria-current`、`view` 查詢參數都不變，只搬移位置與改樣式。導覽保持 `<button>`。`.top-bar` 改為 `.shell` 的直接子元素，內含品牌、`nav.tools`、`#shell-status`、`#brain-indicator`。`#shell-status` 只包 bot 狀態與設定狀態。

### 導覽先維持五項

設計有六項，但收件匣沒有 HTTP 接口也沒有頁面，放上去只會是無法使用的入口；「資料」維持原名，直到內容真的依情境分類。

替代方案：收件匣放佔位頁、或現在就改名「情境」：都讓畫面承諾尚未存在的功能。

### 頁面操作列放在頂部列下方

`.page-actions` 移到 `.workspace` 第一列，不隨內容捲動。設計的儲存列在詳情欄底部，但那依賴先讀後改的分組結構，在 `console-settings-readfirst` 之前先維持全域操作列，才能讓 Save／Apply 在各分區都看得到。

### 字型不載入外部資源

設計稿用 Google Fonts。控制台是 loopback 頁面，也在桌面殼內離線使用，不發外部請求。字型堆疊寫 `Inter, "Noto Sans TC", "Microsoft JhengHei", sans-serif` 與 `"JetBrains Mono", Consolas, monospace`：機器有裝就用，沒裝退回系統字型。

替代方案：把字型檔內嵌進 HTML。Noto Sans TC 體積大（估計值，未量測；以內嵌後 `page.html` 的大小確認），不值得為此增加執行檔體積。

### tokens 映射到現有 CSS 變數

保留 `--bg`、`--text`、`--accent` 等現有名稱並換值，新增缺的語意變數與圓角變數。這樣各頁不必逐一改寫，同時刪除 `catalogue theme` 中與新設計衝突的覆寫（`nav.tools`、`.app-brand`、大寫字距、2px 圓角、30px 區段標題）。

### 雙欄版型以 list-detail 類別提供

新增 `.list-detail`（容器）、`.list-detail-list`（左欄）、`.list-detail-body`（右欄），套用到 `#view-data` 與 `#view-settings .main`，既有的 `nav.side` 作為左欄內容。寬度 800px 以上雙欄且各自捲動；以下改為上下堆疊，由整欄捲動。

只定義不套用會變成死碼，所以這兩頁先用；左欄的目前值摘要與搜尋留給各頁變更。

### 已運行時間只顯示兩個單位

`formatUptime` 改為輸出最大的兩個單位，運行資訊標籤與總覽共用。標籤每 3 秒更新，秒數會造成無意義的變動。

## Implementation Contract

**行為**

- 任何工具頁頂部都看得到導覽、bot 狀態、大腦標籤；右下看得到版本與已運行時間。
- 有未儲存編輯顯示「有未儲存變更」，已存未套用顯示「已儲存待套用」，否則不顯示；點擊前往「設定」且保留目前分區。
- 既有 `view`／`section` 網址、舊網址對應、抽屜 `inert`、日誌輪詢、未儲存警告都不變。

**介面**

```json
GET /api/status
{ "ok": true, "mode": "running", "reason": null, "version": "0.9.3",
  "uptime_seconds": 12, "settings_pending_apply": false }
```

`SettingsState` 新增 `settings_pending_apply: Arc<AtomicBool>`。

| 事件 | 旗標 |
|---|---|
| `PUT /settings/api/config` 成功 | true |
| `PUT` 驗證失敗或寫入失敗 | 不變 |
| 完整 runtime 就緒 | false |
| 設定模式套用失敗，或預檢通過後重建失敗（留在或轉入設定模式） | 不變 |
| process 啟動 | false |

其他設定寫入者（MCP 工具、user-client 登入、模型勾選）不影響旗標。

正常模式預檢失敗時 process 會結束（`supervise` 的狀態機單向：設定→正常），本變更不改此行為；重新啟動後載入的就是已存設定，旗標為 false。

**失敗模式**

- `/api/status` 失敗：bot 狀態顯示「無法連線」（紅點），設定狀態與運行資訊保留最後已知值，工具內容不動，下次成功即恢復。
- 尚未有任何成功回應：bot 狀態顯示「連線中…」，運行資訊標籤隱藏。
- `/api/brain` 失敗或 agent 為 null：顯示「大腦未就緒」。

**驗收**

- `cargo test`、`cargo clippy`
- `node scripts/test-control-panel.cjs` 全數通過
- 真實後端在 1440／1024／390 三種寬度檢查：無水平溢出，頂部列、Save、Apply、運行資訊標籤都可見且未互相遮擋

**範圍**

- 包含：外殼結構、CSS tokens 與衝突覆寫清理、狀態旗標、運行資訊標籤、雙欄版型、對應測試更新。
- 不包含：Goals / Non-Goals 列出的項目；任何 Telegram 或資料庫變更；`docs/design/` 內容變更。

## Risks / Trade-offs

- [CSS 覆寫層次多，改 tokens 可能讓某些頁面對比不足或殘留舊色] → 以 Playwright 截圖逐工具檢查，並搜尋寫死的舊色值
- [頂部列在 390 寬度換行後變高，壓縮內容區] → 接受，符合設計的換行規則；手機版另案處理
- [運行資訊標籤遮住頁面底部內容] → 標籤為小型固定元素，各捲動區保留底部內距，驗收時檢查
- [重建中收到 `PUT`：載入設定之後、`on_ready` 之前儲存的內容會被標記清掉] → 此時段舊 listener 已拆除、新 listener 未就緒，實際上收不到請求
- [`src/settings/page.html` 同時有其他變更進行] → 本變更排在其他控制台變更之前，不並行

## Migration Plan

無資料遷移。回滾只需還原此變更的 commit；`settings_pending_apply` 是新增欄位，舊前端會忽略。
