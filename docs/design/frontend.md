# 控制台前端架構（Frontend Architecture）

控制台前端靜態資源位於 `views/`，以 Go 的 `embed` 內嵌（`views/views.go`），由 `controllers/views` 提供，路徑為 `/static/*`，根路徑 `/` 與 `/settings` 回傳 `index.html`。

## 寫前端前先看：可直接用的共用元件

寫或改控制台（`views/js`）、手機 Mini App（`views/mini`）前，先找這張表：有現成的就用，不要另寫一份。「用在」欄：兩邊＝控制台與 Mini App 都載入（`shared/`）、控制台＝只有控制台載入、Mini＝只有 Mini App 載入。函式名與檔案都核對過原始碼。

### 建元素與讀寫欄位

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `makeEl(tag, className, text)` | 建元素並設 class 與文字 | `shared/element.js` | 兩邊 |
| `el(id)`、`setText(id, text)` | 取節點；文字有變才寫入 | `core/dom.js` | 控制台 |
| `val`、`setVal`、`num`、`optStr`、`optNum` | 讀寫表單欄位（字串、數字、可空值） | `core/dom.js` | 控制台 |
| `parseIdList`、`parseThreadList`、`formatThreadList` | 逗號分隔的編號與話題清單轉換 | `core/dom.js` | 控制台 |
| `escapeHtml(text)` | 跳脫要放進 HTML 字串的文字（一般用 `makeEl`／`textContent`，不要拼 HTML） | `core/dom.js` | 控制台 |
| `miniField(label, control)`、`miniButton(text, className, onClick)` | 面板裡的欄位與按鈕 | `mini/sheet.js` | Mini |

### 錯誤與提示列

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `setMessage(id, text)` | 把文字寫進節點，空白時藏起來；錯誤與提示列用它 | `core/dom.js` | 控制台 |
| `showBanner(kind, text)`、`clearBanner()` | 設定頁的全域橫幅（工作室頁看不到它，別在工作室用） | `core/banner.js` | 控制台 |
| `showStudioResult(kind, text)`、`clearStudioResult()` | 工作室頁自己的訊息列：失敗 alert、成功 status，留到關掉、做下一個動作或換工作室 | `studios/studios.js` | 控制台（工作室） |
| `showPlanningError`、`clearPlanningError` | 規劃工具（總覽、行事曆）的錯誤列 | `planning/todos.js` | 控制台（規劃） |
| `withToolLoading`、`showToolError`、`clearToolError` | 工具載入中、讀取失敗重試 | `shell/page-state.js` | 控制台 |
| `miniToast(text, undo, isError)`、`miniError(error)` | 提示列（可帶「復原」）；錯誤轉成提示 | `mini/sheet.js` | Mini |

### 圖示按鈕

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `iconButton`、`decorateButton` | 圖示按鈕（`btn-icon`／`btn-icon-text`、`tone-*`）；圖示取自頁面自己的 `<symbol id="i-…">` | `shared/icons.js` | 兩邊 |
| `iconSvg`、`setButtonLabel`、`setButtonIcon`、`setButtonTone` | 單獨做圖示，或改已做好按鈕的文字、圖示、色調 | `shared/icons.js` | 兩邊 |

### 日期與時間

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `TAIWAN_TIMEZONE`、`scheduleTimeText(text)` | 台灣時區；API 時間文字轉成「YYYY-MM-DD HH:MM」 | `shared/timezone.js` | 兩邊 |
| `ymd`、`parseYmd`、`daysBetween`、`shiftMonth` | 日期字串與月份加減 | `shared/date.js` | 兩邊 |
| `monthGridStart`、`monthGridWeeks`、`monthRange`、`weekMonday`、`weekDays` | 月曆格與週 | `shared/date.js` | 兩邊 |
| `memoryToday`、`memoryDayLabel`、`memoryExtended` | 台灣時區的今天與記憶有效期 | `shared/date.js` | 兩邊 |
| `calendarSpanCovers(item, date)`、`calendarIsSpan(item)` | 月曆項目的期間是否包含某天、是否跨兩天以上 | `shared/date.js` | 兩邊 |
| （自動）日期／時間欄位空白提示 | `type=date｜time｜datetime-local` 欄位自動加 `data-empty`，不必另外寫 | `core/date-placeholder.js` | 控制台 |

### 實體編號與助理名稱

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `formatEntityRef(kind, id)` | 顯示編號 T-42、S-、A-、F-、M-、P-、W-、H-；畫面上不要自己拼前綴 | `shared/entity-ref.js` | 兩邊 |
| `withAssistantName`、`setNamedText`、`setNamedAttribute`、`assistantNameNode`、`applyAssistantName` | 畫面上指稱助理的文字一律用它們，不寫死名稱 | `core/assistant-name.js` | 控制台 |

### Markdown

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `renderMarkdown(text)` | 有限的 Markdown 轉 DOM 節點，原文一律當文字（不是 HTML） | `shared/markdown.js` | 控制台（Mini 沒載入它） |

### 跟 AI agent 對話的輸入框

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `createChatComposer({ inputId, label, placeholder, maxLength })` | 做出一條對話輸入框（`.chat-composer`：textarea 加按鈕列）的節點；按鈕由呼叫端放進 `actions` | `shared/chat-composer.js` | 兩邊 |
| `setupChatComposer(bar, { onSubmit, isDisabled, beforeKey })` | 接上自動長高、一行／多行排版、Enter 送出、Shift+Enter 換行（選字中的 Enter 不送、空白與 `isDisabled()` 為真時不送）；靜態寫在 HTML 的輸入框也用它 | `shared/chat-composer.js` | 兩邊 |
| `chatComposerSync(bar)` | 重算長高與一行／多行；程式寫入 `textarea.value` 時已自動呼叫 | `shared/chat-composer.js` | 兩邊 |

四個跟 AI agent 對話的輸入框（工作室跟 PM 說、任務頁跟 worker 說、收件匣建議討論、Mini App 建議討論）一律用它，樣式是 `pages.css` 與 `mini.css` 各一組同名的 `.chat-composer*`，送出鈕用 `.chat-composer-send`（圓角方形、accent 底、只有圖示）；錯誤行、提示行與指令選單放在長條外面。

### 待辦：資料、改狀態、新增、參數表

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `todoRecord(id)`、`todoStoreSet`、`todoStoreForget`… | 待辦資料層：每個 id 只存一份，畫面一律從這裡取欄位 | `shared/todo-store.js` | 兩邊 |
| `todoStoreReload(id)` | 控制台讀回單筆待辦（寫入後呼叫） | `planning/todo-store.js` | 控制台 |
| `setTodoStatusWithUndo(todo, nextStatus, options)` | 改待辦狀態；完成或取消時顯示可復原的提示 | `planning/todos.js` | 控制台 |
| `todoCancelButton(todo, options)` | 待辦列的取消鈕 | `planning/todos.js` | 控制台 |
| `postTodo(payload, failText)`、`announceCreatedTodo(id, title, rerender)` | 新增待辦、讀回、重畫、可復原的提示 | `planning/todos.js` | 控制台 |
| `renderTodoParamTable`、`todoParamValues`、`todoParamError`、`todoParamPatch` | 待辦的參數表格與其讀值、驗證、差異 | `shared/todo-params.js` | 兩邊 |

### 收件匣建議的共用邏輯

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `adviceGroups`、`isTrackedAdvice`、`adviceKindLabel`、`adviceDueLabel`、`adviceTodoIds` | 清單分組、類型、追蹤與待辦連結的判斷與標籤 | `shared/advice-memo.js` | 兩邊 |
| `memoDraftOf`、`adviceProposalChanges`、`adviceTrackingRequest` | 記憶草稿預填、討論提議的差異欄位、追蹤區輸入整理 | `shared/advice-memo.js` | 兩邊 |
| `adviceSendProblem`、`newAdviceSendKey`、`adviceSendDestinationNodes` | 一鍵代發：送出前檢查、idempotency key、確認框的目的地說明 | `shared/advice-send.js` | 兩邊 |
| `adviceThreadEntries`、`adviceOutboundLabel`、`ADVICE_THREAD_COMMANDS` | 討論與代發紀錄合併、代發狀態文字、討論輸入框指令 | `shared/advice-send.js` | 兩邊 |
| `diffDraftProposal` | 兩段草稿的差異 | `shared/draft-diff.js` | 兩邊 |

### 確認框與 Toast

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `openConfirmDialog({ title, body, confirmLabel, cancelLabel, danger, onConfirm, … })` | 控制台共用的確認框（`#settings-apply-dialog`）；刪除、停止、重開一律用它，不另做對話框 | `settings/readfirst.js` | 控制台 |
| `showTodoToast(text, onUndo)`、`hideTodoToast()` | 規劃工具的提示（可復原） | `planning/todos.js` | 控制台 |
| `miniTabBadge(name, count)` | 頁籤上的數量，0 不顯示 | `mini/sheet.js` | Mini |
| `miniConfirm(text)`、`miniOpenSheet(title, body, onClose)`、`miniHaptic()` | Mini 的確認框、下方面板、觸覺回饋 | `mini/sheet.js` | Mini |
| `miniApi`、`miniFetch` | 帶通行證的 API 請求 | `mini/api.js` | Mini |

### API 請求與右側抽屜

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `requestJSON(url, { method, body, headers, fallback })` | 對自家 API 的 JSON 請求：body 以 JSON 送出；非 2xx 或本文 `ok` 為 false 時丟 `RequestError`，訊息取 `errors[0].message` 或 `error`；各工具的請求一律用它或包它 | `core/request.js` | 控制台 |
| `RequestError`（`message`、`status`、`body`） | `requestJSON` 丟出的錯誤；`status` 是 HTTP 狀態，連不上時是 0 | `core/request.js` | 控制台 |
| `setupDrawer(name, { isOpen, isBusy, isDirty, close })` | 右側抽屜（`#<name>-drawer-overlay`）的遮罩、關閉鈕、Escape、未儲存確認、離開頁面提醒與 `.shell` inert；回傳 `show`、`hide`、`requestClose` | `shell/drawer.js` | 控制台 |
| `confirmDiscardChanges(onDiscard, title)` | 用共用確認框問要不要放棄未儲存的修改（確認鈕是 danger 的「放棄」） | `shell/drawer.js` | 控制台 |

### 即時事件

| 函式 | 用途 | 檔案 | 用在 |
| --- | --- | --- | --- |
| `onLiveEvent(topic, handler)` | 註冊即時事件（`/api/events`）的處理函式 | `core/events.js` | 控制台 |

### 放哪裡的規則

1. 新的、兩邊（控制台與 Mini App）都會用的純邏輯放 `shared/`：不讀頁面狀態、不呼叫 API，並遵守第 2 節的載入順序（`views/index.html` 與 `views/mini/index.html` 兩邊都要加 `<script>`，順序相同）。
2. 只有控制台用的 DOM 工具放 `core/`；只有某一個工具用的放那個工具的資料夾。
3. 加了共用函式（或改了名稱、搬了檔案），同一個變更裡要更新這張表與第 1 節的檔案說明。
## 1. 檔案結構

```text
views/
├── index.html          # 控制台單頁應用 HTML 結構與 script/style 載入表
├── css/
│   ├── tokens.css      # 色彩、狀態色票、圓角、字級、等寬字型等 CSS 自訂屬性與全域 body 基礎設定
│   ├── shell.css       # 外層 shell 版面、頂部導覽列、頁面操作標題列、狀態膠囊、焦點樣式、日期／時間欄位空白提示、按鈕動態偏好過渡
│   └── pages.css       # 各工具面板專屬樣式（overview, calendar, schedule, data, settings）、工具側欄導覽（nav.side）
├── mini/               # 手機 Mini App（由第二個 listener 的 `/` 與 `/mini/*` 提供，不屬於控制台；不得有行內 script／style，CSP 不允許）
│   ├── index.html      # 頁面骨架、圖示集、依序載入 Telegram 腳本、`/shared/*.js`、`/mini/*.js`
│   ├── mini.css        # 樣式；顏色取自 Telegram 的 `--tg-theme-*` 變數，語意色（知會紫、到期橘）隨 `data-scheme` 分淺深
│   ├── api.js          # 通行證（只在記憶體）、續期、帶通行證的 fetch、圖片轉 blob:
│   ├── sheet.js        # 疊層（詳情頁、下方面板）與 Telegram BackButton、提示列、頁籤數量、觸覺回饋、確認框
│   ├── calendar.js     # 行事曆頁籤（月／週格、當天行程）
│   ├── todos.js        # 待辦頁籤與待辦編輯／新增面板；編輯面板的備註在類型下（至少 6 行、隨內容長高），備註下是預設收合的「參數（N）」區塊（必填連接器參數空白或存檔被參數錯誤擋下時展開），區塊下是來源行（來源是收件匣建議時讀 `GET /mini/api/inbox/advice/{id}` 取標題與連著的待辦，可點回該建議），區塊內是參數表格（shared/todo-params.js，定義讀 `GET /mini/api/todo-param-defs`，讀不到就只列已存的參數）
│   ├── inbox.js        # 收件匣頁籤、建議詳情（記憶草稿、相關、提議、底部按鈕列）
│   ├── thread.js       # 建議討論面板（開著才每 3 秒輪詢）；討論裡併入代發紀錄（你代發）
│   ├── send.js         # 建議一鍵代發：回覆草稿旁的「送出」、每題的「代問」與從下方滑出的確認面板，催促草稿也用這個面板（可帶標題與提示；`POST /mini/api/inbox/advice/{id}/send`，通行證即授權）
│   ├── studio.js       # 工作室頁籤：在等擁有者的決定（`GET /mini/api/studio-decisions`）與詳情頁（選項只選取，按「送出決定」才送；自己寫的和選項只能有一個；處理過的回 409／404 時說明並回清單），沒有其他工作室功能
│   └── app.js          # 入口：頁籤、hash 路由（`#studio/<決定編號>`、`#inbox/<建議編號>`）、網址的 `open`（通知按鈕用）、主題、回到前景時重抓
└── js/
    ├── shared/         # 控制台與手機版共用的純邏輯：不讀頁面狀態，函式名稱與行為不變，最先載入
    │   ├── element.js  # makeEl(tag, className, text)：建元素並設 class 與文字，兩邊的 DOM 建構都用它
    │   ├── timezone.js # TAIWAN_TIMEZONE、scheduleTimeText（API 時間文字換成台灣時間「YYYY-MM-DD HH:MM」）
    │   ├── date.js     # ymd、parseYmd、月曆格（monthGridStart、monthGridWeeks、monthRange）、週（weekMonday、weekDays）、月曆項目的期間（calendarSpanCovers、calendarIsSpan）、台灣時區的今天與記憶有效期加減（memoryToday、memoryDayLabel、memoryExtended）
    │   ├── icons.js    # 按鈕圖示：iconSvg、decorateButton、iconButton、setButtonLabel、setButtonIcon、setButtonTone；圖示集是頁面自己的 <symbol id="i-…">
    │   ├── todo-store.js # 待辦資料層：記錄、清單與日曆項目（todoStore、todoRecord、todoStoreRecords、todoStoreSet、todoStoreFill、todoStoreForget、todoStoreReplaceListed、todoStoreReplaceCompleted、todoStoreListed、todoStoreActive、todoStoreDueOn、todoStoreCompletedOn、todoStoreFillCalendar、todoCalendarPosition）；不含讀 API 的 todoStoreReload（控制台在 planning/todo-store.js）
    │   ├── draft-diff.js # diffDraftProposal：兩段草稿的差異
    │   ├── entity-ref.js # 實體編號的顯示：formatEntityRef(kind, id) → T-42（待辦 T、排程 S、建議 A、followup F、記憶 M、專案 P）；表與 Go 的 domain/entityref 一致，entityRefTableText 與 entityref.Table() 比對
    │   ├── advice-memo.js # isInformationalAdvice、isTrackedAdvice、adviceHeading（建議的顯示標題）、adoptedAdviceTitle（採用提議後的標題）、adviceKindLabel、ADVICE_KINDS／adviceOtherKinds（類型選單）、adviceDueLabel／adviceWaitedDays／adviceTrackingLine（追蹤中的第二行）、memoDraftOf（建議的記憶草稿預填）、adviceGroups（清單的待處理、追蹤中、已轉待辦、已過期）、ADVICE_PROPOSAL_FIELDS／adviceProposalText／adviceProposalChanges（討論提議與目前內容的差異欄位）、adviceTrackingRequest（追蹤區輸入整理與空白檢查）、memoryExpiryLabel、adviceMemoSavedNotice、adviceAutoAskLabel、adviceTodoIds／adviceHasTodo／adviceTodoLabel（建議連著的全部待辦，todo_ids 優先、退回 todo_ref）
    │   ├── advice-send.js # 建議一鍵代發的共用邏輯：advicePlaceholderCount、adviceQuestionAnswered（這一題已有答案就不顯示「代問」）、adviceSendProblem（空白、超過 4096 字、還有 [請填入…]）、newAdviceSendKey、adviceThreadEntries（討論與代發紀錄依時間合併）、adviceOutboundLabel、adviceOutboundFailure（失敗那一則的原因行）、ADVICE_WAITING_LABEL（對方已回覆、等你確認的字樣）、adviceSendTargetParts、adviceSendDestinationNodes（確認框的目的地說明）、adviceSendFailureText、ADVICE_SEND_UNSURE_TEXT、adviceOutboundMeta（代發紀錄的時間行）、ADVICE_THREAD_COMMANDS（討論輸入框的指令；控制台另配各指令的 API）
    │   ├── todo-params.js # 待辦的參數表格（key／value）：控制台的待辦編輯與手機版共用。renderTodoParamTable 畫表格（連接器定義的 key 固定、其他 key 可改名／刪除／新增、看 JSON），todoParamRows／todoParamValues／todoParamError（空白與重複的 key）／todoParamPatch（只含變更的 key，刪除或清空送空字串）讀 DOM 狀態，todoParamShowError 在表格下顯示錯誤
    │   ├── markdown.js # 有限的 Markdown（粗體、斜體、清單、行內與區塊程式碼、引言、http／https 連結）：renderMarkdown 把原文轉成 DOM 節點，原文一律當文字，工作室 PM 對話與任務頁用
    │   └── chat-composer.js # 跟 AI agent 對話的輸入框（createChatComposer、setupChatComposer、chatComposerSync）：自動長高、一行／多行排版、Enter 送出與 Shift+Enter 換行（選字中不送）；樣式在 pages.css 與 mini.css 的 .chat-composer*
    ├── core/           # 基礎 DOM 工具、跨檔全域狀態、全域 banner、即時事件
    │   ├── dom.js      # el, setText, setMessage（寫入錯誤／提示列，空白時藏起來）, val, setVal, num, optStr, optNum, parseIdList, parseThreadList, formatThreadList, escapeHtml
    │   ├── request.js  # requestJSON（對自家 API 的 JSON 請求：本文以 JSON 送出；非 2xx 或 ok 為 false 時丟 RequestError，訊息取 errors[0].message 或 error，status 連不上時為 0）；各工具的請求一律用它或包它
    │   ├── assistant-name.js # 助理顯示名稱：applyAssistantName（讀設定與儲存後呼叫，就地重填標記節點）、setNamedText、setNamedAttribute、assistantNameNode、withAssistantName。畫面上指稱助理的文字一律用它，不寫死
    │   ├── state.js    # 頂層跨工具全域狀態（form, banner, simpleMode, activeTool, settingsDefaults 等）
    │   ├── date-placeholder.js # 日期／時間欄位（date、time、datetime-local）空白時設 data-empty，shell.css 據此顯示中文提示（年/月/日、年/月/日 --:--、--:--）；含程式寫入 value 與動態加入的欄位
    │   ├── banner.js   # showBanner, clearBanner 全域橫幅通知控制
    │   └── events.js   # onLiveEvent、EventSource('/api/events')、resync／重連全量重抓、斷線 30 秒保底輪詢
    ├── shell/          # 控制台外層控制、導覽與狀態
    │   ├── url.js      # 視圖解析與 URL 狀態同步（resolveView, currentView, writeView）
    │   ├── page-state.js # 工具載入中（withToolLoading）、讀取失敗重試（showToolError, clearToolError）與狀態容器管理
    │   ├── status.js   # 系統狀態／大腦／收件匣與工作室數字重抓、Uptime 格式化、日誌更新、頂端列新版膠囊（renderUpdatePill、refreshUpdatePill；下載中每秒重抓 /settings/api/update；actOnUpdatePill 按下不跳頁，有新版→下載、ready→重新啟動、下載中不動作，失敗顯示「更新失敗」3 秒；updateRequest 與設定的「更新」區共用）
    │   ├── changelog.js # 版本標示開啟更新紀錄對話框、GET /api/changelog 渲染、localStorage 未讀紅點
    │   ├── nav.js      # 頂部八個工具切換導覽與快捷跳轉（showTool, data-tool, data-go）
    │   ├── checklist.js # 「下一步」清單：完成畫面與總覽共用（GET /api/onboarding、onboarding 事件；「不再顯示」以 POST /api/onboarding/dismiss 存在伺服器，只收起總覽的清單）
    │   ├── drilldown.js # 640px 以下清單／詳情單欄點進去與返回控制（drilldownOpen, drilldownBack, isDrilldownViewport）
    │   └── drawer.js   # 右側抽屜的共用開關（setupDrawer：遮罩、關閉鈕、Escape、未儲存確認、離開頁面提醒、.shell inert）與放棄修改的確認（confirmDiscardChanges）；記憶、Agent、心跳抽屜用它
    ├── planning/       # 規劃工具
    │   ├── todo-store.js # 控制台讀回單筆待辦（todoStoreReload，GET /api/todos/{id}）；待辦資料層本身在 shared/todo-store.js：每個待辦 id 只有一份完整記錄（todoRecord）、清單與月曆只留 id、寫入後 todoStoreReload 讀回
    │   ├── todos.js    # 待辦狀態、改狀態與新增的共用流程（setTodoStatusWithUndo、todoCancelButton、postTodo、announceCreatedTodo：寫入、讀回、重畫、可復原的提示）、待辦列渲染、快速新增卡片、復原提示（Toast）、右鍵選單、編輯器（打開時一律先 GET /api/todos/{id}；右欄參數表格先藏起來、連接器定義到齊才一次顯示；來源是收件匣建議時讀 GET /api/inbox/advice/{id} 取標題與連著的待辦）
    │   ├── overview.js # 總覽週列、分欄待辦清單（逾期、選定日、未排日期）、頁內新增、進行中工作渲染
    │   └── calendar.js # 行事曆網格、狀態色條與圖例、日明細狀態循環、頁內新增、規劃資料載入
    ├── schedule/       # 自動化工具（URL `view=schedule`；內含排程、追蹤事項、外部同步三個區塊）
    │   ├── rule.js     # 排程規則白話化與時間格式化（scheduleRuleText, scheduleTimeText）
    │   ├── list.js     # 排程清單與狀態篩選標籤頁、狀態推導與選取連動（refreshSchedules）
    │   ├── automation.js # 左側子選單（排程／追蹤事項／外部同步／心跳）與各項摘要、區塊切換（showAutomationSection）、唯讀的追蹤事項清單（GET /api/followups?status=）、心跳區塊的升級提示（先不要 記在 localStorage）、今日筆數（GET /api/heartbeat/today）與自訂項目（GET/PUT /api/heartbeat/checklist）；外部同步區塊的內容由 settings/todo-sync.js 渲染
    │   ├── rule-editor.js # 共用規則編輯器（形狀解析、cron 組合、preview 呼叫）
    │   ├── detail.js   # 排程右欄詳情、先讀後改欄位、草稿與儲存列、暫停/恢復/刪除操作
    │   └── create.js   # 一句話草稿、排程規則編輯與確認建立
    ├── inbox/          # 收件匣工具（URL `view=inbox`）
    │   ├── list.js     # 收件匣左欄清單、分組（partitionInbox：待確認、建議、追蹤中（第二行等誰與期限或已等天數）、已轉待辦、原生 details 已過期）、摘要行與空狀態
    │   ├── photos.js   # 建議詳情的圖片縮圖（GET /api/inbox/advice/{id}）與放大對話框（原生 dialog，Escape 關閉）
    │   ├── detail.js   # 候選詳情與加入待辦（處理中狀態）、建議詳情各段、草稿占位標示與複製、略過與復原
    │   ├── memo.js     # 建議的類型標籤選單（知會／待辦／追蹤，選另外兩種）、追蹤區（等誰、等什麼、期限的編輯，`POST /api/inbox/advice/{id}/tracking`）、催（`POST /api/inbox/advice/{id}/nudge` 的草稿放進送出框）與結案、記憶草稿卡（就地編輯、取代舊記憶、記下來）與詳情底部的相關區
    │   ├── thread.js   # 建議討論面板（和大腦討論）、輸入與送出、思考中狀態、草稿提議差異與採用/保留、已回答標示連動；討論裡併入代發紀錄（你代發、未送出：原因）
    │   └── send.js     # 建議一鍵代發：討論串帶 `send` 才在回覆草稿旁畫「送出」、每題旁畫「代問」；確認框（#advice-send-overlay，在 .shell 外）寫明聊天名稱與 chat id、話題與被回覆那句，可改字；送出前讀 `GET /api/inbox/send-token`，帶 `X-Telebrain-Send-Token` 與每次打開確認框換新的 idempotency_key
    ├── data/           # 情境工具（URL `view=data`）
    │   ├── nav.js      # 情境狀態與載入、左欄（總覽、全域、專案、聊天）與搜尋、標題區、情境選取（showDataSection, selectContext）、共用請求工具（ctxSend）
    │   ├── memory.js   # 全域／聊天／總覽的記憶清單、新增（範圍即目前情境）、先讀後改編輯與刪除確認
    │   ├── projects.js # 專案設定（啟用、可寫確認、先讀後改欄位，立即 PUT）、新增專案表單與刪除確認
    │   └── sessions.js # 依情境篩選的對話紀錄表格與本地時區時間
    ├── usage/          # 用量工具（URL `view=usage`，section 是期間 today｜7d｜30d）
    │   └── usage.js    # GET /api/usage 的四張卡、依用途表格、後端與模型、趨勢長條圖；只在顯示分頁與切換期間時讀，token 沒回報寫「未回報」
    ├── studios/        # 工作室工具（URL `view=studios`，section 是 W-<n>）
    │   └── studios.js  # GET /api/studios 的左欄清單與新增／編輯表單（AI Provider 下拉取自 /settings/api/config 的 claude-code Provider、專案複選取自 /api/projects）、GET /api/studios/{id} 的指派框、窗口與 worker 卡片（停止先確認）、回報清單（打開未讀回報送已讀）；收到即時事件 `studios` 重讀，保留輸入中的任務與展開的回報；不顯示 AI 即時輸出；800px 以下單欄、沒有 drill-down
    ├── settings/       # 設定工具
    │   ├── state.js    # 設定工具狀態（dirty 檢查、快照比較、表單變更監聽與未儲存提示）
    │   ├── chat.js     # 設定側欄分類切換（showSection）、聊天分類、允許名單收合列與摘要
    │   ├── agent-home.js # Agent 詳情裡來自家的部分：解析路徑與 gitignore 提醒、可存取專案、記憶列與 skill 列（/settings/api/agents…）、儲存後取得新 agent 編號（adoptSavedAgents）、agentRequest
    │   ├── agent-drawer.js # 記憶檔與 skill 的右側編輯抽屜（#agent-drawer-overlay，在 .shell 外）：讀寫、新增與刪除 skill、未儲存確認；直接寫入家裡的檔案，不經設定存檔
    │   ├── agents.js   # Agent 左欄清單與右欄詳情（身分、模型、工作環境、記憶、Skill）：搜尋、先讀後改欄位、啟用切換、刪除確認框與「改為停用」、模型選擇連動、collectAgents
    │   ├── models.js   # AI Provider 區的分頁與各 profile 模型型錄：搜尋與顯示全部過濾、模型啟用即時勾選與反饋
    │   ├── inbox.js    # 收件匣區的四個分頁（私訊／群組／摘要與保留／帳號連線）：私訊與群組共用一個面板、分頁名稱帶已勾選數，主動建議在摘要與保留；監聽的對話就地勾選並立即存（PUT /settings/api/setup/inbox，連續勾選排隊、失敗還原）、帳號狀態與斷線提示（inboxAccount, refreshUserClientStatus）；已勾選的對話下面有「允許自動詢問」（`allow_auto_ask`，隨監聽一起存；`features.advice_auto_ask` 關著時呈灰色）
    │   ├── home-topics.js # 聊天區「主場話題 ID」的單選對話框（GET /settings/api/chat/home-threads，開著每 2 秒重抓；「使用」只填欄位）
    │   ├── form.js     # 表單資料收集（collect）、填入（fillForm）、欄位驗證錯誤處理（showFieldErrors）
    │   ├── todo-types.js # 待辦類型分組：清單、新增、改名、上下移、刪除確認，立即呼叫 /api/todo-types
    │   ├── todo-sync.js  # 外部同步（顯示在自動化工具的「外部同步」區塊，不在設定頁）：間隔、預設連接器、連接器卡片（上次同步、套用的類型、參數選項、待重試與缺參數待辦），以及置中對話框裡的三步連接器編輯器（連線、對應欄位、試推與儲存；原始範本文字框是欄位對照表的唯一資料來源）
    │   ├── brain-guides.js # 各 AI Provider 的安裝與登入教學（install／login 步驟、可複製指令、官方連結）
    │   ├── brain-setup.js # 精靈的「選擇 AI Provider」步驟（startBrainSetup）與共用的教學節點（brainGuideNodes）、握手（handshakeResult）
    │   ├── miniapp.js  # 手機 Mini App 區：監聽狀態（`GET /api/status` 的 `miniapp`，由 status.js 呼叫 renderMiniAppStatus）與隨連接埠、對外網址更新的 Cloudflare Tunnel 步驟（用 brain-setup.js 的 brainStepList）
    │   ├── providers.js # AI Provider 區所選分頁：安裝狀態、重新檢查、教學、限制、各 Provider 的指令／參數／環境變數編輯與建立 Agent；claude-code 的帳號資料夾、登入指令與登入狀態（loadClaudeAccounts），改資料夾存檔前的確認（confirmAccountFolderChange），新增與刪除 claude-code Provider（addClaudeProvider, deleteProviderItem；agents.js 的 refreshAgentProviderOptions 重建 Agent 的 Provider 下拉）（collectProviders, defaultProviderId, validateProviderInputs, markProvidersSaved）；agent 列的 Provider 選項由它提供
    │   ├── setup.js    # 首次設定精靈：步驟列與一次一步、token 格式檢查、對話偵測（POST /settings/api/setup/detect）、續填 cookie、啟動前摘要、儲存並啟動（submitFirstStart，POST /settings/api/setup/start）、啟動步驟（轉到執行中控制台並等啟動完成）與完成畫面（refreshSetupSteps, enterSetupMode, showSetupStarting, awaitStartup, showCompletionView）
    │   ├── port-conflict.js # 設定模式因 port 被占用時的頁面與「改用空的 port」（POST /settings/api/setup/use-free-port）
    │   ├── inbox-setup.js # 收件匣連接元件（#inbox-connect）：申請教學、登入使用者帳號、勾選監聽聊天、主動建議；兩種外殼——精靈第 5 步內嵌（openInboxSetup, leaveInboxSetup）與設定頁置中對話框（openInboxConnect 的 connect／relogin 模式，已存 API 金鑰時跳過金鑰步驟）
    │   ├── external-ai.js # 外部 AI 連線頁：入口狀態卡與三步準備清單（GET /api/status 的 mcp_gateway，由 status.js 呼叫 renderExternalStatus）、已連接的 AI 卡片與「⋯」選單、連接／修改／換鑰匙的原生 dialog（#external-dialog，在 .shell 外；/settings/api/mcp-clients）；鑰匙只存在打開中的對話框
    │   ├── ai-overview.js # AI 總覽（三張卡與安裝狀態，資料取自表單與 providers.js）與大腦頁的工作指示對話框
    │   ├── updates.js  # 設定的「更新」區（refreshUpdate, renderUpdate）：版本、更新說明（排版同更新紀錄對話框，只放文字節點；行內程式碼共用 changelog.js 的 appendChangelogItemText）、依狀態啟用的四個按鈕與自動檢查開關（/settings/api/update…，下載中每秒重抓）
    │   ├── readfirst.js # 先讀後改列初始化與狀態刷新（initializeReadfirstRows, refreshReadfirstRows）、分組清單摘要與搜尋過濾、共用確認框（openConfirmDialog）
    │   └── actions.js  # 設定載入（load）、儲存（persistSettings）、儲存與套用（runSettingsAction；底部提示條的「儲存」只存檔，「儲存並套用」／「套用」先開確認視窗）
    └── app.js          # 入口腳本，最後載入；啟動即時事件、初次 refreshShell 與頁面載入（load）
```

## 2. 載入順序規則

前端維持原生 JavaScript 與 Classic Scripts，不使用 JSX、打包工具或 npm 相依，亦不使用 ES Modules。

- **CSS 載入與覆寫順序**：
  CSS 依 `tokens.css`、`shell.css`、`pages.css` 順序載入。當選擇器具有相同特異度（specificity）時，後者覆蓋前者。
- **待辦欄位一律從資料層取**：`shared/todo-store.js`（資料層）與 `planning/todo-store.js`（讀回）必須在 `todos.js`、`overview.js`、`calendar.js` 之前載入。待辦只在資料層存一份（依 id，欄位照 API）；`planningCalendarItems`、`overviewCalendarItems` 與各清單只留 id（月曆另留日期與時間）；畫面渲染與事件處理一律用 `todoRecord(id)` 取欄位，不自己拼欄位、不存本地狀態（沒有 `_localStatus`）。PATCH、POST 成功後呼叫 `todoStoreReload(id)`（`GET /api/todos/{id}`）再重畫；`todos` 即時事件的整頁重讀（`GET /api/todos`、`/api/todos/completed`、`/api/calendar`）也寫進資料層。記錄每次寫入換成新物件，編輯器等需要比對的地方拿到的是快照。
- **日期／時間欄位的空白提示**：`<input type="date|time|datetime-local">` 空白且未聚焦時，瀏覽器內建提示（依 WebView2 語系）以 `opacity: 0` 隱藏，改由 `shell.css` 的 `::before` 顯示固定中文提示；`core/date-placeholder.js` 負責維護 `data-empty`（`input`／`change` 事件、`HTMLInputElement.prototype.value` 寫入、`MutationObserver` 監看動態加入的欄位）。新增日期欄位只需使用這三種 `type`，不必另外標記；`value` 與送出資料不受影響。
- **不使用模組語法**：所有腳本不得使用 `import`、`export` 陳述式。
- **不使用非同步屬性**：所有 `<script>` 標籤一律置於 `</body>` 之前，不得加上 `async`、`defer` 或 `type="module"` 屬性。
- **依賴順序載入**：瀏覽器依 HTML 標籤順序同步解析並執行。
  1. `js/shared/` 最先載入：控制台與手機版共用的純邏輯，只依賴同在 `shared/` 的檔案（`element.js → timezone.js → date.js → icons.js → todo-store.js → draft-diff.js → entity-ref.js → advice-memo.js → advice-send.js → todo-params.js → markdown.js → chat-composer.js`），不讀頁面狀態，也不呼叫 API；新增共用函式必須符合這一條。
  2. `js/core/` 緊接在後：包含基礎工具（`el()`、`requestJSON()`）、頂層狀態宣告與 `events.js`（`onLiveEvent`／`startLiveEvents`）。
  3. 各功能工具腳本：頂層程式碼僅能存取 `shared/`、`core/` 與所屬檔案內的識別字；跨工具呼叫必須延遲至函式或事件回呼中。其中自動化工具腳本依 `rule.js → list.js → automation.js → rule-editor.js → detail.js → create.js` 依序載入；收件匣工具依 `list.js → photos.js → detail.js → memo.js → thread.js → send.js` 依序載入。
  4. `js/app.js` 必須最後載入：註冊頁首／日誌等即時事件、呼叫 `startLiveEvents()`、初次 `refreshShell` 以及初始資料載入。
- **按鈕圖示**：圖示一律取自 `index.html` 開頭的圖示集；腳本用 `iconButton`／`decorateButton`，靜態 HTML 寫同樣的 class（`btn-icon` 或 `btn-icon-text`＋`btn-label`、`tone-*`）與 `<use href="#i-…">`。名稱以「刪除」「移除」「取消」「放棄」「停用」開頭的動作鈕是紅色：控制台帶 `tone-danger`（或腳本以 `tone: 'danger'`、`setButtonTone(…, 'danger')` 設定），Mini App 帶 `danger`；狀態選項、選單項目與確認框的確認鈕除外。
- **無行內程式**：`index.html` 不得包含行內 `<style>` 或不含 `src` 的 `<script>` 區塊。

## 3. 內嵌與建置

`views/views.go` 以 `//go:embed index.html css js mini` 在編譯期把檔案內嵌進執行檔，執行時不讀磁碟：

- 修改 HTML、CSS 或 JS 後必須重新建置（`go run .` 或 `make build`）才會生效；執行中的執行檔不受檔案變更影響。
- 執行檔自帶前端檔案，可以複製到任何機器獨立執行，不依賴原始碼目錄。
- 新增頂層資料夾或檔案時，要同步更新 `views/views.go` 的 `//go:embed` 清單。

載入順序（第 2 節）、共用元件表與原始碼是否一致、`shared/` 只依賴 `shared/`、紅色動作鈕由 `views/frontend_rules_test.go` 檢查，跟著 `go test ./...` 跑，不需要瀏覽器。

前端的瀏覽器回歸測試是 `scripts/test-views.cjs`（`npm run test-views`；Playwright 版本固定在根目錄的 `package.json` 與 `package-lock.json`，`npm ci` 後再 `npx playwright install chromium`；`PLAYWRIGHT_MODULE`、`CHROMIUM_EXECUTABLE`、`UI_REVIEW_DIR` 可指定套件、Chromium 與截圖目錄）。手機 Mini App 的畫面測試是 `scripts/test-mini.cjs`（`npm run test-mini`，同樣的工具與環境變數，以假的 `Telegram.WebApp` 與假的 `/mini/api` 跑真正的 `views/mini` 與 `views/js/shared`）。兩者的瀏覽器 context 預設時區 `Asia/Taipei`、語系 `zh-TW`，Node 端以 `ui-check.cjs` 的 `pinTimezone` 設 `TZ=Asia/Taipei` 並確認 `Date` 真的照它算（沒生效就直接失敗，例如 Windows 上太舊的 Node），結果不受本機時區影響，Windows 上也一樣；要測其他時區的情境在該測試自己指定 `timezoneId`。兩支腳本以 `scripts/ui-check.cjs` 註冊與執行測試：一個測試失敗不會停下後面的測試，跑完印出通過與失敗的數目及每個失敗的名稱、所在行與第一行錯誤，有失敗時結束碼為 1；`UI_TEST_FILTER` 只跑名稱含該字串的測試（沒有任何測試符合時算失敗），`UI_TEST_LIST=1` 只列出測試名稱與所在行、不開瀏覽器，`UI_TEST_FAIL_FAST=1` 在第一個失敗後停止。
