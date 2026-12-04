## Context

- 控制台約 240 個按鈕：真 SVG 圖示 4 個（`#add-agent`、`#todo-sync-close`、`#agent-drawer-close`、`#changelog-close`），文字符號當圖示約 24 個，其餘純文字。
- 現有 SVG 都手寫在按鈕內（`viewBox="0 0 16 16"`），樣式在 `views/css/shell.css` 的 `.icon-add`、`.dialog-close-icon`。沒有共用圖示函式；按鈕工廠有 `ctxButton`（views/js/data/nav.js）、`brainElement`（settings）、`todoTypeButton`（views/js/settings/todo-types.js），都只產生文字按鈕。
- 現有色彩變數：`--danger`、`--accent`（views/css）。

## Design Source

- Source: 擁有者確認的原型 `dist/proto/icons-c.html`（2026-12-04，Agent 頁示範）。
- Cache: `.spectra/design-cache/console-icon-buttons/icons-c.html` 與 `icons-c.png`。

| 項目 | 值 |
| --- | --- |
| 圖示 | 24×24 viewBox 線條圖示，顯示 16px，`fill:none`、`stroke:currentColor`、`stroke-width:2`、圓角端點 |
| 只有圖示的按鈕 | 32×32，透明底、無框；hover 底 `#F4F4F5`、框 `--border`；清單旁的新增鈕 36×36 有框白底 |
| 提示 | 按鈕下方 6px，黑底 `#18181B` 白字 12px，圓角 6px |
| 紅（危險） | `--danger`（原型 `#B42318`），hover 底 `#FEF3F2`、框 `#F3C1BD` |
| 綠（啟用） | 原型 `#15803D`，hover 底 `#F0FDF4`、框 `#BBF7D0` |
| 藍（確定） | `--accent`（原型 `#2449D8`），hover 底 `--selected` |
| 圖示加文字 | 圖示與文字間距 6px；放棄為紅字紅框 |
| 圖示清單 | home、calendar、inbox、clock（自動化）、folder（情境）、gear、plus、pencil、trash、x、check、chevron-left、chevron-up、chevron-down、chevron-right、refresh、copy、power、save、undo、apply（重啟箭頭） |

## Goals / Non-Goals

**Goals:**

- 一份共用圖示表與一個建立圖示按鈕的函式，所有圖示由它產生。
- 依 spec 分類替換全部頁面的按鈕，行為不變。

**Non-Goals:**

- 不改按鈕行為、版面位置、流程；不加圖示字型或外部套件。

## Decisions

### 圖示表用內嵌 SVG symbol

在 `views/index.html` 放一份隱藏的 `<svg>` 內含各 `<symbol>`，按鈕以 `<use href="#i-…">` 引用。替代方案：每顆按鈕內嵌完整 path——放棄，重複且難改；圖示字型——放棄，需外部資源。

### 共用函式 iconButton

新增 `views/js/shell/icons.js`（載入順序在其他頁面腳本之前）：`iconButton({ icon, label, tone, withText })` 回傳按鈕元素，設定 `aria-label`、`data-tip`、色調 class；既有工廠 `ctxButton`、`brainElement`、`todoTypeButton` 改為需要圖示時呼叫它。靜態 HTML 的按鈕直接寫同樣的 class 與 `<use>`。

### 提示用 CSS 而非 title

以 `[data-tip]` 搭配 `:hover`、`:focus-visible` 的偽元素顯示，鍵盤焦點也看得到；不使用瀏覽器原生 `title` 延遲提示。

### 讀屏名稱沿用舊文字

只有圖示的按鈕 `aria-label` 等於改前文字（列內動作可加對象，如「刪除 crm-update」），既有 spec 與 `scripts/test-views.cjs` 以文字找按鈕的斷言改用 accessible name 即可延用。

## Implementation Contract

**行為**：依 spec 的三類替換；顏色依「Action colors」；頂端導覽圖示加文字。按鈕點擊行為、啟停條件、確認對話框都不變。

**介面**：`iconButton({ icon: string, label: string, tone?: 'danger'|'success'|'accent', withText?: boolean }): HTMLButtonElement`；CSS class `.btn-icon`（只有圖示）、`.btn-icon-text`（圖示加文字）、`.tone-danger`、`.tone-success`、`.tone-accent`。

**失敗模式**：圖示 id 不存在時函式仍產生帶文字的按鈕（不顯示空白按鈕），並在 console 警告。

**驗收**：`scripts/test-views.cjs` 新增情境：無文字符號圖示殘留、只有圖示的按鈕都有 accessible name 與提示、刪除鈕平常為紅色、停用中的 agent 顯示綠色啟用鈕、頂端六項有圖示；既有情境以 accessible name 找按鈕後全部通過。擁有者目視驗收各頁。

**範圍**：在內——所有頁面與對話框、抽屜的按鈕。不在內——設定側欄與分頁文字、單選選項、設定精靈步驟說明、行為變更。

## Risks / Trade-offs

- [只有圖示不好認] → 提示與讀屏名稱；主要動作保留文字。
- [替換量大易漏] → 測試斷言無文字符號圖示殘留，並逐頁分任務。
- [既有測試以文字找按鈕] → 統一改用 accessible name 查找。

