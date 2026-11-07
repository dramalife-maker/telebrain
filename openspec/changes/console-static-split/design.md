## Context

控制台是 `src/settings/page.html` 單一檔案（3,244 行，其中 CSS 約 447 行、HTML 約 548 行、JS 約 2,240 行，由標籤行號計算），以 `include_str!` 編成 `PAGE_HTML`，由 `settings_page` 回應 `GET /` 與 `GET /settings`。

- JS 是原生 classic script，沒有 JSX 或建置步驟。`el()` 定義得比第一次在頂層使用的位置晚，目前靠同一 `<script>` 內的 function hoisting 運作。hoisting 不跨 script。
- CSS 有多層覆寫，後面的規則會蓋掉前面的規則，所以規則的相對順序會影響畫面。
- `src/settings/tests.rs` 有 161 處 `PAGE_HTML`，分布在 31 個測試（grep 量測）。
- `scripts/test-control-panel.cjs` 讀 `page.html` 後由 Playwright route 回應，其他路徑全走 mock。
- `same_origin_guard` 掛在整個設定 router 上，設定 router 再與 MCP router merge。
- `build.rs` 只呼叫 `tauri_build::build()`。桌面視窗 navigate 到本機 HTTP URL，不使用 `frontendDist` 載入控制台。
- `.gitattributes` 規定所有文字檔為 LF。
- `src/static/` 已存在且是空資料夾，未被 git 追蹤。

參考：Claude-Code-Mini-App 的 `internal/static/AGENT.md`。該專案是 Go＋React，只沿用全域 script、順序即依賴、開發讀磁碟與正式嵌入的規則。

## Goals / Non-Goals

**Goals:**

- 前端位於 `src/static/`，每個工具有自己的資料夾
- `cargo run` 下改 JS、CSS、HTML 後重新整理即生效
- release 執行檔不依賴磁碟上的前端檔案
- 畫面、互動、API 與拆檔前相同
- 每個斷言讀取它所屬的檔案，不再有整包字串

**Non-Goals:**

- 不改 React、不引入 JSX、打包工具或 npm 相依
- 不改任何行為、文案、版面或 API，不順手重構函式
- 不做導覽第六項、總覽重排等後續 console 頁面工作
- 不修改 `PRODUCT.md`（使用者有未 commit 的改動），裡面「單一 `page.html`」的敘述由使用者處理

## Decisions

### 維持原生 JS 與 classic script

搬檔不重寫。138 個頂層宣告（量測自拆檔前的 script 區塊）照原內容切檔，共用同一個全域作用域，幾乎不動邏輯，既有瀏覽器測試能直接驗證。

替代方案：

- React：等於重寫約 2,240 行，且 Rust 端要另找 JSX 轉譯方案。
- ES modules：`import` 綁定是唯讀的，`pendingApply` 這類跨檔賦值的共用狀態要全部改寫，不符合只搬檔。

### 以 rust-embed 提供靜態檔

`#[derive(Embed)]` 指向 `src/static/`，使用 `mime-guess` feature。debug 從磁碟讀，release 嵌入，不啟用 `debug-embed`。新增檔案只需改 `index.html`。

`build.rs` 加上 `cargo:rerun-if-changed=src/static`，新增或刪除檔案時 release 才會重編。

替代方案：`include_str!` 每檔一條，要重編且要維護路由表；`include_dir` 要重編。

### 靜態檔路由與快取標頭

- `GET /static/{*path}`：存在回 200 與正確 `Content-Type`，不存在回 404。
- 所有回應都帶 `Cache-Control: no-cache`，升級後不會新 HTML 配舊 JS。
- `GET /` 與 `GET /settings` 回傳 `index.html`，同樣帶此標頭。
- `index.html` 一律用絕對路徑 `/static/...`。
- 路由掛在現有設定 router 內，沿用 `same_origin_guard`。

### 資料夾依工具劃分

資料夾與導覽、後續 `console-*` 變更對應，不沿用 Mini-App 的 `hooks/chat/session` 分類。

```text
src/static/
├─ index.html
├─ css/
│  ├─ tokens.css
│  ├─ shell.css
│  └─ pages.css
└─ js/
   ├─ core/        el()、共用狀態、banner 與小工具
   ├─ shell/       導覽、URL、狀態輪詢、大腦標籤
   ├─ planning/    總覽、行事曆、待辦、agent 進行中
   ├─ schedule/    排程清單、抽屜
   ├─ data/        記憶、專案、對話紀錄
   ├─ settings/    表單讀寫、聊天、Agent、模型、收件匣、儲存與套用
   └─ app.js       最後載入，執行初次 load
```

### script 載入順序規則

- `core/` 最先載入，只放不依賴其他檔案的東西。
- 其他檔案的頂層程式只能使用 `core/` 與自己檔案內的宣告；跨工具呼叫必須在事件處理函式或函式內。
- `js/app.js` 最後載入。
- 所有 `<script>` 放在 `</body>` 前，不得加 `async`、`defer`、`type="module"`。
- 不得寫 `import`、`export`。

### CSS 維持原有覆寫順序

三個 CSS 檔依 `tokens`、`shell`、`pages` 載入。規則移到不同檔案不能改變互相覆寫的結果；若某條規則搬動後會改變結果，就把它留在能維持原順序的檔案。以計算樣式比對為準，不以分類整齊為準。

### 測試先合併再逐檔

先讓 `PAGE_HTML` 變成測試專用的 `LazyLock<String>`，依 `index.html` 順序合併所有檔案，斷言不動，用來證明搬檔沒有改變內容。拆完後逐批把斷言改到所屬檔案，最後刪除合併字串。

搬檔與改斷言分開，失敗時才分得出是哪一邊的問題。

### 拆檔前先建立計算樣式基準

開始拆 CSS 前，在 1440／1024／390 對五個工具擷取截圖與計算樣式作為基準，每批搬檔後比對。

## Implementation Contract

**行為**

- 畫面、互動、URL、API 回應與拆檔前相同。
- `GET /`、`GET /settings` 回傳 `index.html`；`GET /static/js/app.js` 回傳該檔。

**介面**

| 請求 | 回應 |
|---|---|
| `GET /static/js/app.js` | 200，`Content-Type` 為 JavaScript，`Cache-Control: no-cache` |
| `GET /static/css/tokens.css` | 200，`Content-Type: text/css`，`Cache-Control: no-cache` |
| `GET /static/nope.js` | 404 |
| `GET /static/../Cargo.toml`、`GET /static/%2e%2e/Cargo.toml` | 404，不回傳 repo 檔案內容 |
| 帶跨源 `Origin` 的 `GET /static/js/app.js` | 403 |

**失敗模式**

- debug 建置讀不到 `index.html`：回 500 與純文字錯誤，不 panic。
- script 順序錯誤：瀏覽器 `ReferenceError`，由 `test-control-panel.cjs` 的 `pageerror` 收集後判定失敗。

**驗收**

- `cargo fmt --check`、`cargo test`、`cargo clippy`（不新增警告）、`node scripts/test-control-panel.cjs`
- 計算樣式與截圖在 1440／1024／390 五個工具都與基準相同
- release 執行檔在拆檔後的前端內容被暫時改動時，仍回應嵌入時的內容

**範圍**

- 包含：搬檔、路由、相依、`build.rs`、測試遷移、文件更新。
- 不包含：Goals / Non-Goals 排除的項目；任何函式邏輯或文案修改。

## Risks / Trade-offs

- [頂層程式引用尚未載入的檔案，載入時 `ReferenceError`] → 依載入順序規則切檔，瀏覽器測試的 `pageerror` 會擋下
- [CSS 搬動改變覆寫結果] → 每批比對計算樣式
- [`const`／`let` 在宣告前被使用] → 共用狀態集中在 `core/`
- [改動行數大，review 困難] → 每批結束都維持測試通過，搬檔批次只搬不改
- [搬動 `index.html` 時 Tauri 視窗或舊分頁快取舊頁面] → `Cache-Control: no-cache`
- [debug exe 搬到別處會找不到前端] → 記錄在 `docs/design/frontend.md`；`cargo run` 與 release 不受影響
- [新增相依增加編譯時間] → 接受

## Migration Plan

無資料遷移。回滾只需還原此變更的 commit。
