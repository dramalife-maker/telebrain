## Context

設定工具左側目前四個分類（聊天、大腦、Agent、系統）。`#model-catalog` 與 Agent 目錄編輯器同在 `data-section-panel="agents"`。`showSection` 在 `name === 'agents'` 時呼叫 `loadModelCatalogCard('claude-code')`。REST（`GET /api/models`、`PUT /api/models/toggle`）與 sqlite 快取不改。

## Goals / Non-Goals

**Goals:**

- 設定內部分類改為五個：聊天、大腦、Agent、模型、系統
- 模型清單只出現在「模型」分類；Agent 分類只編輯 Agent 目錄
- `claude-code` 自動載入改綁「模型」分類啟用

**Non-Goals:**

- 不改模型 REST、toggle、seed／CLI 刷新語意
- 不改大腦／Agent 列的模型下拉（仍 `GET /api/models`、只列 enabled）
- 不把模型清單做成頂層工具（仍在 Settings 內）
- 不重做卡片佈局或虛擬捲動

## Decisions

### 內部分類鍵用 `models`

新增 `data-section="models"` 與 `data-section-panel="models"`。側欄文案「模型」。順序：聊天、大腦、Agent、模型、系統（Agent 之後、系統之前）。

備選：放在 Agent 之前——拒絕，因為操作者多半先編 Agent 再去管清單。

### `#model-catalog` 整塊搬到新 panel

DOM 從 agents panel 移到 models panel，四張卡片與既有 class／`data-refresh-profile` 不變。`showSection` 改為 `name === 'models'` 時才 `loadModelCatalogCard('claude-code')`。進入 Agent 不再觸發該載入。

備選：Agent 與模型雙重顯示——拒絕，這次就是要拆開。

### 欄位錯誤對應不新增 models

`sectionFor` 沒有模型清單欄位；toggle 失敗仍顯示在卡片上。不必為 `models` 加 field→section 對應。

## Implementation Contract

**行為：** Settings 左側五個分類。開啟 Settings 仍先顯示聊天。「模型」顯示 `#model-catalog`；「Agent」沒有該區塊。第一次進入「模型」時自動載入 claude-code 快取清單；cursor／kiro／codex 仍要按刷新。啟用 checkbox 與刷新失敗保留舊清單的行為不變。儲存／套用仍送整份 config。

**介面：** `data-section="models"`。JS：`showSection('models')` 觸發 claude-code 自動載入。API 路徑不變。

**失敗模式：** 與現況相同（HTTP 錯誤顯示在卡片、toggle 失敗還原 checkbox）。搬動 DOM 不引入新錯誤通道。

**驗收：** `page_html_*` 斷言五個 `data-section`；`#model-catalog` 落在 `data-section-panel="models"`、不在 agents；`showSection` 在 models 時載入 claude-code。`cargo test --lib settings::tests`。

**範圍：** `src/settings/page.html`、`src/settings/tests.rs`。不改 handlers／store／profile CLI。

## Risks / Trade-offs

[操作者仍習慣在 Agent 找清單] → 側欄「模型」緊接 Agent；Agent 頁不再放清單。

[進 Agent 不再預載 claude-code] → 下拉仍走 `GET /api/models`（無 refresh），不依賴模型 tab 是否開過。
