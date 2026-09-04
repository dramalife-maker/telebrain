## Context

`sqlite-brain-briefing` 已把模板存進 SQLite；NULL／空白走 `default_brain_briefing_template()`。Settings 大腦分類只有 textarea，NULL 時顯示空，使用者看不到預設內容。

## Goals / Non-Goals

**Goals:**

- 提供「載入預設」按鈕，把內建模板填入編輯器。
- 預設文案與程式組裝用的模板同源。
- 載入只改表單，不自動 PUT／不重送 session。

**Non-Goals:**

- 不在空白時自動預填（仍顯示空＝用預設）。
- 不做「在預設上追加」合併語意。
- 不把載入後未改的內容自動正規化回 NULL（使用者若載入後存檔，可整份寫入 DB；組裝結果與預設相同即可）。
- 不改 briefing 組裝或 `{{agents}}` 規則。

## Decisions

### 預設文案由 API 回傳，不在前端複製

`default_brain_briefing_template` 改為可被 settings 讀取（例如 `pub(crate)`）。`GET /settings/api/config` 在既有 payload 外加唯讀欄位（例如頂層 `defaults.brain_briefing`），內容為該函式回傳字串。PUT 忽略此欄位；前端不得在 `page.html` 硬編碼同一份長文。

### 大腦分類「載入預設」按鈕

按鈕在 briefing textarea 旁。點擊後將 `defaults.brain_briefing` 寫入 `f-brain.briefing`。若 API 尚未回傳 defaults（載入失敗），按鈕應提示或保持不可用，不得填空字串假裝成功。

### 載入可覆寫編輯器現有內容

不彈確認框（單人本機 Settings）。說明文字可一句提示「會覆寫目前編輯內容」。

## Implementation Contract

**Behavior**

- 操作者在大腦分類可按「載入預設」，textarea 變成與內建模板相同（含 `{{agents}}`）。
- 未按儲存前不寫 DB、不重送 ACP session。

**Interface**

- GET config 回應含唯讀 `defaults.brain_briefing`（字串）。
- UI：`f-brain.briefing` + 載入預設控制項。

**Failure modes**

- defaults 缺失時不得靜默清空 textarea。

**Acceptance**

- 頁面測試：大腦分類有載入預設控制。
- API／單元：GET 的 defaults 與 `default_brain_briefing_template()` 一致。
- 載入後 collect 的 `brain.briefing` 等於該預設字串。

**Scope**

- In: 暴露預設、GET 附帶、UI 按鈕與測試。
- Out: 自動預填、合併編輯、存檔正規化、組裝邏輯變更。

## Risks / Trade-offs

- [載入後存檔把預設寫進 DB] → 可接受；清空欄位仍可回到 NULL／內建路徑。
- [GET payload 變大] → 預設字串約數 KB，本機 Settings 可接受。
