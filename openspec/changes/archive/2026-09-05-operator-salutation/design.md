## Context

大腦 briefing 已有可選模板與 `{{agents}}`；啟動 hello 只報 brain agent／model。運算子要可設定「對自己的稱呼」，用於 hello 與 briefing。

## Goals / Non-Goals

**Goals:**

- Settings 大腦分類可存「對運營者的稱呼」
- 非空時：hello 帶入稱呼；briefing 將 `{{operator}}` 替換成該字串
- 空／NULL：hello 不帶稱呼；`{{operator}}` 替換成空字串；不因缺佔位而附加稱呼句

**Non-Goals:**

- 不改已開啟 session 的 briefing（與現有 briefing 存檔語意一致）
- 不改 Telegram 顯示名稱／username 自動同步
- 不強制預設暱稱字串

## Decisions

### 欄位名與位置

`app_settings.operator_salutation`（TEXT，NULL／空白＝未設定）；記憶體 `Config.brain.operator_salutation: Option<String>`；API JSON `brain.operator_salutation`。放在 Brain（與 briefing 同區），不放 Chat。

### hello 句式

- 空：`Hi, I'm back。我目前使用：{agent}（{model?}）`
- 非空：`Hi, {salutation}，I'm back。我目前使用：{agent}（{model?}）`（salutation 為 trim 後非空字串）

### briefing 佔位

常數 `{{operator}}`。組裝順序：先處理 `{{operator}}`（有則替換、無則不附加），再處理既有 `{{agents}}` 規則。內建預設模板加入一句含 `{{operator}}` 的稱呼指引；空值替換後模型依文案略過特定稱呼。

### Settings UI

大腦分類單行輸入；說明：空＝不帶稱呼；briefing 可用 `{{operator}}`。briefing 編輯器既有說明一併提及 `{{operator}}`。

## Implementation Contract

- **Behavior**: 設定頁可讀寫稱呼；hello／新開主場 session briefing 依上列規則帶入或省略。
- **Interface**: DB 欄 `operator_salutation`；`brain.operator_salutation`；佔位 `{{operator}}`；`briefing(stored, agents, operator_salutation)`（或同等參數）。
- **Failure modes**: trim 後空白存 NULL；過長字串與既有 TEXT 欄一致不另設硬上限（除非專案已有通用長度驗證）。
- **Acceptance**: 單元測 hello 有／無稱呼；briefing 替換／空替換／無佔位不附加；Settings GET／PUT 往返；schema 補欄。
- **Scope in**: schema、Config、hello、briefing、Settings UI／API、相關測試與規格。
- **Scope out**: 既開 session 重送、自動從 Telegram 取名、inbox／digest。
