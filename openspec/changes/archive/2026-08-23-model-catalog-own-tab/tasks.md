## 1. 測試先行

- [x] 1.1 寫失敗測試：`PAGE_HTML` 的 Settings 內部分類為五個 `data-section`（`chat`／`brain`／`agents`／`models`／`system`），側欄有「模型」文案，且 `data-section-panel="models"` 存在（Requirement「Settings page left navigation」「App-level tools」；Decision「內部分類鍵用 `models`」）。驗證：新或改寫的 `page_html_*` 測試在改 HTML 前失敗。
- [x] 1.2 寫失敗測試：`#model-catalog` 與四張 profile 卡片、`claude-code` 無刷新、其餘有 `data-refresh-profile`，全部落在 `data-section-panel="models"`；`data-section-panel="agents"` 不含 `#model-catalog`；`showSection` 在 `models` 時呼叫 `loadModelCatalogCard('claude-code')`，在 `agents` 時不呼叫（Requirement「Model catalog view in Models section」；Decision「`#model-catalog` 整塊搬到新 panel」）。驗證：既有 `page_html_agent分類含模型清單區塊`（或後繼測試）在搬 DOM 前失敗。

## 2. 頁面結構

- [x] 2.1 側欄在 Agent 與系統之間插入「模型」按鈕（`data-section="models"`），並新增對應 panel（Decision「內部分類鍵用 `models`」）。驗證：1.1 通過。
- [x] 2.2 把 `#model-catalog` 從 Agent panel 移到模型 panel，滿足不再適用的 Requirement「Model catalog view in Agent section」；Agent panel 只留 Agent 目錄編輯器；`showSection` 改為進入 `models` 才自動載入 claude-code（Decision「`#model-catalog` 整塊搬到新 panel」「欄位錯誤對應不新增 models」）。驗證：1.2 通過。

## 3. 迴歸

- [x] 3.1 `cargo test --lib settings::tests` 全過，確認聊天／大腦／Agent／系統分類、模型下拉 `GET /api/models`、toggle 路徑字串仍在 `PAGE_HTML`。驗證：該測試套件通過。
