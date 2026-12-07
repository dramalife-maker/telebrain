## Why

心跳只在 `HEARTBEAT.md` 有內容時才跑。擁有者的清單是空的，所以心跳形同沒用。擁有者 2026-12-06／07 以 grill-me 決定（Q1–Q6），也確認了原型 `dist/proto/heartbeat.html`：

- 加上四個預設檢查，由系統先查資料，有新狀況才叫 AI 寫成一則提醒。
- 同一件事同一個狀態只提一次，逾期之類的每天最多再提一次。
- 每天最多 20 則。

## What Changes

- **設定**：`heartbeat` 加四個開關 `check_due`、`check_inbox`、`check_stuck`、`check_preview`。擁有者已同意新增這些 app_settings 鍵。
- **新安裝的預設值**：
  - 心跳開啟。
  - 作用時段 08:00–21:00。
  - 快到期／逾期、收件匣積壓兩項開。
- **既有安裝**：不改開關與時段，設定頁顯示提示，可以一鍵打開預設檢查。
- **四個檢查**（門檻寫死，台灣時間）：
  - **快到期／逾期**：有時間的，2 小時內到期算快到期；到期時間已過，或到期日早於今天，算逾期。只有日期、到期日是今天的，在當天第一次心跳提醒。
  - **收件匣積壓**：待辦類型的開啟中建議，沒有轉成待辦，送出超過 4 小時。
  - **卡住的進行中**：進行中的待辦超過 3 天沒更新。
  - **行事曆預告**：每天 08:00 以後第一次心跳，列出今天的待辦與排程。
- **防重複**：
  - 新表記錄提過的「對象＋狀態」。同一個狀態只提一次；狀態升級時再提。
  - 逾期、積壓、卡住，每天最多再提一次，在當天第一次找到時提。
  - 只有訊息真的送出，才算提過。
- **合併與上限**：
  - 一次心跳的所有發現合成一個 AI turn、一則訊息。
  - 每天送出 20 則後當天不再跑；被擋下的發現隔天再出現。
- **AI 呼叫時機**：
  - 沒有發現、清單也是空的，就不叫 AI。
  - 清單有內容，照舊每次都跑，並附上預設檢查的發現。
- **安全**：給 AI 的事實只有待辦標題與時間、建議編號、截短並清理過的聊天名稱，不放建議摘要（那是不受信任內容）。
- **設定頁**：
  - 心跳區塊依原型改版：總開關、間隔、時段、四個勾選、自訂項目、今日已發 n/20 則。
  - 升級提示的「先不要」記在瀏覽器裡。

## Non-Goals

- 門檻可以調整。
- 晨報與晚報的排程（另用排程功能做）。
- 改變心跳的發送目標或 busy 處理方式。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `heartbeat`：修改「HEARTBEAT.md gates and drives each heartbeat」；新增「Heartbeat preset checks」「Heartbeat reports each finding once per state」「Heartbeat merges findings and caps daily messages」「Heartbeat defaults and settings section」。

## Impact

- Affected specs: heartbeat
- Affected code:
  - 設定與心跳：domain/settings（HeartbeatConfig、預設值）、domain/heartbeat（檢查、提示詞）、services/heartbeat
  - 資料庫：cmd/rdbms/migrate/files（新表）、database/repository
  - 畫面：views/js/settings（心跳區塊）
  - 測試與文件：scripts/test-views.cjs、contract-tests、AGENTS.md、CHANGELOG.md
