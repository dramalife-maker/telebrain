# 控制台前端架構（Frontend Architecture）

控制台前端靜態資源位於 `src/static/`，以 `rust-embed` 提供給內建 axum 伺服器，路徑為 `/static/*`，根路徑 `/` 與 `/settings` 回傳 `index.html`。

## 1. 檔案結構

```text
src/static/
├── index.html          # 控制台單頁應用 HTML 結構與 script/style 載入表
├── css/
│   ├── tokens.css      # 色彩、狀態色票、圓角、字級、等寬字型等 CSS 自訂屬性與全域 body 基礎設定
│   ├── shell.css       # 外層 shell 版面、頂部導覽列、頁面操作標題列、狀態膠囊、焦點樣式、按鈕動態偏好過渡
│   └── pages.css       # 各工具面板專屬樣式（overview, calendar, schedule, data, settings）、工具側欄導覽（nav.side）
└── js/
    ├── core/           # 基礎 DOM 工具、跨檔全域狀態、全域 banner、即時事件
    │   ├── dom.js      # el, setText, val, setVal, num, optStr, optNum, parseIdList, parseThreadList, formatThreadList, escapeHtml
    │   ├── state.js    # 頂層跨工具全域狀態（form, banner, simpleMode, activeTool, settingsDefaults 等）
    │   ├── banner.js   # showBanner, clearBanner 全域橫幅通知控制
    │   └── events.js   # onLiveEvent、EventSource('/api/events')、resync／重連全量重抓、斷線 30 秒保底輪詢
    ├── shell/          # 控制台外層控制、導覽與狀態
    │   ├── url.js      # 視圖解析與 URL 狀態同步（resolveView, currentView, writeView）
    │   ├── page-state.js # 工具載入中（withToolLoading）、讀取失敗重試（showToolError, clearToolError）與狀態容器管理
    │   ├── status.js   # 系統狀態／大腦／收件匣數字重抓、Uptime 格式化、日誌更新
    │   ├── changelog.js # 版本標示開啟更新紀錄對話框、GET /api/changelog 渲染、localStorage 未讀紅點
    │   ├── nav.js      # 頂部五大工具切換導覽與快捷跳轉（showTool, data-tool, data-go）
    │   └── drilldown.js # 640px 以下清單／詳情單欄點進去與返回控制（drilldownOpen, drilldownBack, isDrilldownViewport）
    ├── planning/       # 規劃工具
    │   ├── date.js     # 日期計算、月份範圍、本地日期與週起始計算（週一至週日）
    │   ├── todos.js    # 待辦狀態、待辦列渲染、快速新增卡片、復原提示（Toast）
    │   ├── overview.js # 總覽週列、分欄待辦清單（逾期、選定日、未排日期）、頁內新增、進行中工作渲染
    │   └── calendar.js # 行事曆網格、狀態色條與圖例、日明細狀態循環、頁內新增、規劃資料載入
    ├── schedule/       # 排程工具
    │   ├── rule.js     # 排程規則白話化與時間格式化（scheduleRuleText, scheduleTimeText）
    │   ├── list.js     # 排程清單與狀態篩選標籤頁、狀態推導與選取連動（refreshSchedules）
    │   ├── rule-editor.js # 共用規則編輯器（形狀解析、cron 組合、preview 呼叫）
    │   ├── detail.js   # 排程右欄詳情、先讀後改欄位、草稿與儲存列、暫停/恢復/刪除操作
    │   └── create.js   # 一句話草稿、排程規則編輯與確認建立
    ├── inbox/          # 收件匣工具（URL `view=inbox`）
    │   ├── list.js     # 收件匣左欄清單、分組（待確認、建議、原生 details 已過期）、摘要行與空狀態
    │   ├── detail.js   # 候選詳情與加入待辦（處理中狀態）、建議詳情各段、草稿占位標示與複製、略過與復原
    │   └── thread.js   # 建議討論面板（和大腦討論）、輸入與送出、思考中狀態、草稿提議差異與採用/保留、已回答標示連動
    ├── data/           # 情境工具（URL `view=data`）
    │   ├── nav.js      # 情境狀態與載入、左欄（總覽、全域、專案、聊天）與搜尋、標題區、情境選取（showDataSection, selectContext）、共用 DOM 與請求工具（ctxEl, ctxSend）
    │   ├── memory.js   # 全域／聊天／總覽的記憶清單、新增（範圍即目前情境）、先讀後改編輯與刪除確認
    │   ├── projects.js # 專案設定（啟用、可寫確認、先讀後改欄位，立即 PUT）、新增專案表單與刪除確認
    │   └── sessions.js # 依情境篩選的對話紀錄表格與本地時區時間
    ├── settings/       # 設定工具
    │   ├── state.js    # 設定工具狀態（dirty 檢查、快照比較、表單變更監聽與未儲存提示）
    │   ├── chat.js     # 設定側欄分類切換（showSection）、聊天分類、允許名單收合列與摘要、進階設定切換
    │   ├── agents.js   # Agent 搜尋、可收合清單渲染、啟用切換、刪除確認框與「改為停用」、模型選擇連動
    │   ├── models.js   # 模型型錄 profile 分頁渲染、搜尋與顯示全部過濾、模型啟用即時勾選與反饋
    │   ├── inbox.js    # 收件匣規則、白名單獨立分組（私訊／群組分頁與最近對話挑選）、個人帳號先讀後改列與 user-client 登入表單
    │   ├── form.js     # 表單資料收集（collect）、填入（fillForm）、欄位驗證錯誤處理（showFieldErrors）
    │   ├── todo-types.js # 待辦類型分組：清單、新增、改名、上下移、刪除確認，立即呼叫 /api/todo-types
    │   ├── todo-sync.js  # 外部同步分組：間隔、預設連接器、類型對應、連接器清單，以及右側抽屜裡的五步連接器編輯器
    │   ├── setup.js    # 首次設定兩步驟：token 格式檢查、對話偵測（POST /settings/api/setup/detect）與選取、手動填寫、儲存並啟動與完成畫面（refreshSetupSteps, enterSetupMode, showSetupDone）
    │   ├── readfirst.js # 先讀後改列初始化與狀態刷新（initializeReadfirstRows, refreshReadfirstRows）、分組清單摘要與搜尋過濾、共用確認框（openConfirmDialog）
    │   └── actions.js  # 設定載入（load）、儲存（persistSettings）、套用重啟（runSettingsAction）
    └── app.js          # 入口腳本，最後載入；啟動即時事件、初次 refreshShell 與頁面載入（load）
```

## 2. 載入順序規則

前端維持原生 JavaScript 與 Classic Scripts，不使用 JSX、打包工具或 npm 相依，亦不使用 ES Modules。

- **CSS 載入與覆寫順序**：
  CSS 依 `tokens.css`、`shell.css`、`pages.css` 順序載入。當選擇器具有相同特異度（specificity）時，後者覆蓋前者。
- **不使用模組語法**：所有腳本不得使用 `import`、`export` 陳述式。
- **不使用非同步屬性**：所有 `<script>` 標籤一律置於 `</body>` 之前，不得加上 `async`、`defer` 或 `type="module"` 屬性。
- **依賴順序載入**：瀏覽器依 HTML 標籤順序同步解析並執行。
  1. `js/core/` 必須最先載入：包含基礎工具（`el()`）、頂層狀態宣告與 `events.js`（`onLiveEvent`／`startLiveEvents`）。
  2. 各功能工具腳本：頂層程式碼僅能存取 `core/` 與所屬檔案內的識別字；跨工具呼叫必須延遲至函式或事件回呼中。其中排程工具腳本依 `rule.js → list.js → rule-editor.js → detail.js → create.js` 依序載入；收件匣工具依 `list.js → detail.js → thread.js` 依序載入。
  3. `js/app.js` 必須最後載入：註冊頁首／日誌等即時事件、呼叫 `startLiveEvents()`、初次 `refreshShell` 以及初始資料載入。
- **無行內程式**：`index.html` 不得包含行內 `<style>` 或不含 `src` 的 `<script>` 區塊。

## 3. Debug 與 Release 建置差異

靜態檔案透過 `rust-embed` crate 提供（`#[folder = "src/static/"]`）：

- **Debug 建置（`cargo build` / `cargo run`）**：
  `rust-embed` 預設直接從原始碼磁碟路徑（`src/static/`）讀取檔案。修改 HTML、CSS 或 JS 後，重新整理瀏覽器即可直接生效，無需重新編譯 Rust 執行檔。
- **Release 建置（`cargo build --release`）**：
  編譯期由 `rust-embed` 將 `src/static/` 下所有檔案內嵌至二進位執行檔內。執行時完全不存取磁碟檔案，對前端檔案的修改不會影響執行中的二進位檔。
- **檔案變更觸發重編**：
  `build.rs` 包含 `println!("cargo:rerun-if-changed=src/static");`，當 `src/static/` 有檔案新增、刪除或修改時，release 建置會自動重新編譯內嵌資源。

## 4. Debug 執行檔限制

- **磁碟路徑依賴**：
  Debug 模式下編譯出的執行檔（`target/debug/telebrain.exe`）依賴建置時原始碼目錄 `src/static/` 的絕對路徑。
- **搬移限制**：
  若將 debug 執行檔複製或移動至其他機器，或移動至原始碼路徑不存在的環境，要求靜態資源時會因找不到磁碟檔案失敗：根路徑 `/` 與 `/settings` 會回傳 HTTP 500，而靜態資源路由 `/static/*` 會回傳 HTTP 404。
- **正式發布要求**：
  獨立分發、部署或安裝為系統服務時，必須使用 `cargo build --release` 產生的二進位檔。
