## Why

使用者在收件匣建議討論中請大腦去某個專案查資料，大腦回覆「我沒有讀檔的工具」並建議改用 `/task`。大腦的系統提示明確寫「你自己不讀檔、不改檔、不跑指令」，工作目錄是空資料夾；使用者希望建議討論時大腦能直接查專案內容。

## What Changes

- 只在「建議討論那一輪」（`Brain::handle` 判定訊息屬於某則建議的回覆鏈）開放大腦唯讀查專案：
  - 允許：讀檔、搜尋、列出檔案，路徑必須位於已啟用專案的資料夾內。
  - 拒絕並寫入稽核紀錄：寫檔、改檔、刪檔、執行指令（含可寫專案）；任何位於已啟用專案資料夾以外、或無法判定路徑的讀取請求。
- 建議討論那一輪的 prompt 加上可讀專案清單（名稱與路徑）與「只能讀、不能改」的說明；系統提示其餘部分不變。
- 一般對話（非建議討論輪次）的權限與提示行為不變。

## Non-Goals (optional)

- 不收緊一般對話既有的權限檢查（使用者決定維持現狀）。
- 不讓大腦在建議討論中寫檔、執行指令或讀取專案以外的路徑。
- 不新增大腦交辦 agent 的工具。
- 不改控制台介面。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-advice-thread`: 建議討論輪次中大腦可唯讀查已啟用專案。

## Impact

- Affected specs: `inbox-advice-thread`
- Affected code:
  - Modified: src/brain.rs（建議討論輪次旗標、權限檢查、prompt 附註）
  - Modified: src/agents/base.rs 或各 profile（若需要從 `PermissionAsk.raw` 取出路徑的共用函式）
  - Modified: src/brain.rs 測試
