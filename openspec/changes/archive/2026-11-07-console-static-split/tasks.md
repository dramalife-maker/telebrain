## 1. 靜態檔服務

- [x] 1.1 實作「以 rust-embed 提供靜態檔」與「靜態檔路由與快取標頭」：把 `src/settings/page.html` 原封不動搬成 `src/static/index.html`，加入 `rust-embed`（`mime-guess` feature），`build.rs` 加 `cargo:rerun-if-changed=src/static`，`GET /`、`GET /settings` 回傳嵌入的 `index.html`，新增 `GET /static/{*path}`，完成「Static frontend assets」與「Built-in settings page」。依「測試先合併再逐檔」，`src/settings/tests.rs` 的 `PAGE_HTML` 改成測試專用的 `LazyLock<String>`，斷言內容不動；`scripts/test-control-panel.cjs` 改讀 `src/static/index.html`，並由磁碟回應 `/static/*`。驗證：新增測試涵蓋 Implementation Contract 介面表的 5 列；`cargo test`、`node scripts/test-control-panel.cjs` 通過。
- [x] 1.2 實作「拆檔前先建立計算樣式基準」：在 `src/static/index.html` 尚未拆分時，以 Playwright 於 1440／1024／390 對五個工具擷取截圖與全部可見元素的計算樣式，存到 repo 外的暫存資料夾，比對腳本不進 repo。驗證：重複擷取兩次，兩次比對無差異。[after: 1.1]

## 2. 拆分前端（只搬不改）

- [x] 2.1 實作「CSS 維持原有覆寫順序」：`<style>` 搬到 `css/tokens.css`、`css/shell.css`、`css/pages.css`，`index.html` 以 `<link>` 載入。驗證：與 1.2 基準比對無差異；`node scripts/test-control-panel.cjs` 通過。[after: 1.2]
- [x] 2.2 依「script 載入順序規則」搬出 `js/core/`：`el()` 等基礎工具與跨檔共用的頂層 `let`／`const`，並排在所有 `<script>` 最前面。其餘程式暫留 inline script。驗證：`test-control-panel.cjs` 無 `pageerror` 且全數通過。[after: 2.1]
- [x] 2.3 依「資料夾依工具劃分」搬出 `js/shell/`：導覽、URL、狀態輪詢、大腦標籤。驗證：同 2.2，並與 1.2 基準比對無差異。[after: 2.2]
- [x] 2.4 搬出 `js/planning/`：總覽、行事曆、待辦、agent 進行中。驗證：同 2.3。[after: 2.3]
- [x] 2.5 搬出 `js/schedule/` 與 `js/data/`：排程清單與抽屜、記憶、專案、對話紀錄。驗證：同 2.3。[after: 2.4]
- [x] 2.6 搬出 `js/settings/`：表單讀寫、聊天與白名單、Agent、模型、收件匣與 user-client、儲存與套用。驗證：同 2.3。[after: 2.5]
- [x] 2.7 把剩餘 inline script 搬到 `js/app.js` 並排在最後，`index.html` 不再有 inline `<style>` 或 inline `<script>`。完成「Frontend script loading」的載入規則。驗證：同 2.3；`index.html` 搜尋不到 `<style` 與不含 `src` 的 `<script`。[after: 2.6]

## 3. 測試改逐檔斷言

- [x] 3.1 把 shell 與 planning 相關斷言改成讀取所屬檔案，新增測試專用的 `asset(path)` 輔助函式，HTML 結構斷言讀 `index.html`。斷言的預期內容不變。驗證：`cargo test --lib settings` 通過。[after: 2.7]
- [x] 3.2 把 schedule、data、settings 相關斷言改成讀取所屬檔案。驗證：`cargo test --lib settings` 通過。[after: 3.1]
- [x] 3.3 刪除合併字串與 `PAGE_HTML`，並新增「Frontend script loading」的檢查：`index.html` 引用的檔案都存在、`js/` 下每個檔案都有被引用、沒有 `async`／`defer`／`type="module"`、`js/app.js` 最後、沒有 `import`／`export` 陳述式。刪除 `src/settings/page.html` 相關的 `include_str!` 並更新 `src/settings/mod.rs` 模組註解。驗證：`grep PAGE_HTML src` 無結果，`cargo test` 通過。[after: 3.2]

## 4. 文件

- [x] 4.1 新增 `docs/design/frontend.md`（結構、載入順序規則、debug 與 release 差異、debug exe 的限制），`docs/design/console.md` 與 `docs/design/implementation-gap.md` 的 `page.html` 指向改為 `src/static/`，專案 `CLAUDE.md` 加一行指向此文件。不修改 `PRODUCT.md`。驗證：`grep -rn "page.html" docs/design CLAUDE.md` 只剩描述歷史的內容；內容審閱。[after: 3.3]

## 5. 整體驗收

- [x] 5.1 跑完整檢查，確認「維持原生 JS 與 classic script」的規則成立。驗證：`cargo fmt --check`、`cargo test`、`cargo clippy`（警告數不增加）、`node scripts/test-control-panel.cjs` 全數通過，與 1.2 基準比對無差異。[after: 4.1]
- [x] 5.2 驗證 release 嵌入與真實後端。`cargo build --release` 後，用 repo 外的暫存資料庫以 `--console` 啟動 release 執行檔，暫時改動一個 `src/static/js/` 檔案，確認回應仍是嵌入時的內容，驗完還原並刪除暫存資料。接著以 `restart-telebrain` 的 psmux 路徑重啟正式後端，確認改 JS 後重新整理即生效（驗完還原），`/api/status` 為 `running`，1440／1024／390 五個工具無 console 錯誤、無水平溢出。驗證：附 API 回應與截圖路徑。[after: 5.1]
