## Context

`briefing(agents)` 在 `src/brain.rs` 硬編碼開場說明，並動態附加 enabled agent 列表。執行期設定已在 `app_settings`（singleton id=1），Settings UI 經 `GET/PUT /settings/api/config` 讀寫。專案／thread 另有 `system_prompt`，語意不同：briefing 是 main-chat 新建 session 的固定開場輪。

## Goals / Non-Goals

**Goals:**

- 將 briefing 固定文案改為 SQLite 可編輯模板。
- Agent 列表仍由程式產生並注入。
- Settings UI 可編輯；空值＝內建預設。
- 變更只影響之後新建／rebuild 的 session。

**Non-Goals:**

- 不把專案／thread `system_prompt` 合併進 briefing。
- 不在存檔時對現行 ACP session 重送 briefing 或強制 `/reset`。
- 不驗證使用者自訂文案是否仍含 FYR／memory／richMessage 等產品契約句（僅內建預設保證）。
- 不做多語模板或多 profile briefing。

## Decisions

### 欄位放在 `app_settings.brain_briefing`

可空 `TEXT`。NULL 或 trim 後空白 → 使用程式內建預設（抽出 `default_brain_briefing_template()`，內容等同今日硬編碼固定段）。`ensure_column` 升級既有庫。

### Agent 注入用 `{{agents}}`

組裝時：
1. 取模板（DB 或預設）。
2. 產生 agent 區塊文字（與現況相同：每個 enabled agent 一行 `  · name：desc`）。
3. 若模板含 `{{agents}}`，整段替换該佔位符；否則在模板末尾附加一空行 + agent 列表行。

預設模板結構：固定說明…… → `可用的 agent（開 topic 時可指定）：` → `{{agents}}` → 空行 → `回話簡短直接…`。

### 生效時機

`Brain` 組 briefing 時讀目前設定中的模板。Settings PUT 更新 DB；已開啟 session 不重送。下一次 `is_new` 路徑（含 `/reset`）才用新模板。

### Settings UI

在「大腦」分類加 textarea，說明：空白＝內建預設；`{{agents}}` 為 agent 列表佔位。GET 在 NULL 時顯示空；PUT 空字串寫入 NULL。

### 不經 Config 熱路徑快取錯誤值

將 `brain_briefing` 納入 Config load／save。實作時對齊既有 `put_config` 重載語意，不另發明快取層。

## Implementation Contract

**Behavior**

- 新 main-chat session 的 briefing 來自模板（或預設）+ agent 注入。
- Settings 可讀寫；空白存 NULL。
- 存檔不重送現行 session。

**Interface**

- DB: `app_settings.brain_briefing TEXT NULL`
- Config JSON: `brain.briefing`
- Placeholder: `{{agents}}`

**Failure modes**

- 欄位缺失由 migrate 補上。讀寫失敗沿用既有 settings 錯誤路徑。

**Acceptance**

- 單元測試：NULL→預設；自訂含 `{{agents}}`；無佔位附加；空字串當預設。
- Settings 測試：頁面控件；GET／PUT round-trip。
- 既有 briefing 契約測試打在預設模板上仍過。

**Scope**

- In: schema、settings load/save、brain 組裝、Settings UI、測試。
- Out: 強制 reset、模板 lint、多 briefing。

## Risks / Trade-offs

- [使用者刪掉必要指引] → 僅預設保證契約；UI 註明空白＝預設。
- [PUT 後進程內 config 未刷新] → 對齊現有 settings 套用語意。
- [預設模板與程式雙份] → 預設只維護一處，測試鎖要點。

