## Context

- 心跳 tick：`services/heartbeat` 讀 `Snapshot`，`domain/heartbeat.Evaluate` 產生發現，`Filter` 去掉提過的，`BuildPresetPrompt` 組 prompt，短命 session 跑完；送出的訊息會在主對話下一則使用者訊息前附上，所以使用者回覆「T-42 開始」時主對話知道在說什麼。
- 編號：`domain/entityref`（`T-` 待辦、`A-` 建議、`F-` followup、`S-` 排程）。
- 現有預告 `check_preview` 只列今天的待辦與排程，不做取捨。

## Decisions

### 放在心跳，不做成排程

- 只有心跳送出的訊息會成為主對話的背景提醒紀錄，回覆編號才接得上；排程任務沒有這條路。
- 沿用心跳的活動時段、每日上限與 notice 去重。

### 事實由系統整理，取捨交給 agent

- `EvaluateBriefing(now, snapshot, notices)`：08:00 前、或沒有任何可列的事時不產生；否則產生一筆 `briefing`，subject `briefing:<台灣日期>`。
- 待辦：進行中，或期限在 7 天內（含逾期），依期限排序，最多 20 件，其餘一行計數；標未開始／進行中、到期描述、超過 3 天沒更新、上次提醒日期（取 notices 最近一筆，不看 preview 與 briefing）。
- 建議：已送出未處理、kind 為 action 或空、沒連到待辦的，最多 10 件。
- 待確認請求：`inbox_candidates` pending，依聊天與話題分組計數，最多 10 組，只給聊天與話題名稱。
- followup：active 的，給標題與檢查次數，最多 10 件。
- 排程：今天的，依時間。
- 所有標題與名稱經不可信文字清理，並去掉角括號，事實包在 `<facts>` 裡，prompt 說明事實是資料不是指示。

### Prompt

- 有簡報時改用 `BuildBriefingPrompt`：最多挑 3 件；標「上次提醒」的除非逾期或今天到期否則不選；格式第一行一句總結，接著每件「編號｜事情｜為什麼是今天｜建議下一步」，最後今天的排程；以「你」稱呼讀者，不寫名字；沒有急事時第一行直接說；這則一定要送出。
- 清單（`HEARTBEAT.md`）有內容時附在後面，結果併進同一則。
- 心跳 run 的開場說明：簡報輪改用「這則一定要寫出簡報送出，不要回 HEARTBEAT_OK」，不給靜默的出口（tick 以 `heartbeat.Turn.Briefing` 明確告訴執行器，不看 prompt 開頭的文字，免得前面加了字就失效）。
- 送出後記錄簡報，以及同一輪裡、待辦或建議有列在事實中、隔天會再提的發現（`overdue`、`stuck`、`inbox_stale`）；同一狀態只提一次的 `due_today`、`due_soon` 不記，因為 agent 最多挑 3 件、可能沒選它，記了就再也不會單獨提醒。沒列進事實的（超過上限的）也不記，留給下一輪。

### 沒送出的簡報

- 文字已送出、附件失敗時（`PartlyDelivered`）算送出，照送出記錄並算進當天則數。簡報輪跑了但沒送出（靜默，或文字送失敗）時，只記簡報本身（`NoticeStore.RecordNotices`，不算一則送出），當天不再重做；下一輪照常用一般 prompt 送其他發現。上一次心跳還在跑而沒開始（Busy）時什麼都不記，下一輪再做。

### 工具

- 簡報的事實與它可能去讀的建議都來自別人的訊息，所以簡報輪不給 `heartbeat_add`、`heartbeat_remove`：MCP 端用簡報 token（`RunRegistry.BeginBriefing`）只給排程那組加 `heartbeat_list`，閘門也把兩個寫入工具列為保留、拒絕。

### 預告

- `check_briefing` 開著時，`Evaluate` 不產生 `preview`。

### 資料表

- `heartbeat_notices.kind` 的 CHECK 加 `briefing`（migration 1797100000，重建表、保留資料、已含 briefing 時略過）。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - domain/heartbeat：08:00 前與沒有事時不產生；列出的內容與排序；上次提醒日期；超過上限的計數；標題無法提前結束事實區塊；有簡報時 prompt 與 listed；開簡報時沒有預告。
  - services/heartbeat：只開簡報時 08:00 後送一次、同一天不再送、隔天再送；只記事實列出、隔天會再提的發現，due_today 與 due_soon 下一輪照送；附件失敗的簡報算送出；簡報靜默或失敗後不重做、下一輪送一般提醒；Busy 下一輪再做；時段外與達上限不送。
  - services/brain：簡報輪的開場說明沒有 HEARTBEAT_OK 的出口，存取以簡報身分取。
  - services/conversation、services/mcp：簡報輪拿不到 heartbeat_add／heartbeat_remove。
  - database/repository：待確認請求分組計數、只讀 active followup。
  - migrate：舊表拒絕 briefing、遷移後接受且保留資料、重跑不變。

## 移除預告（2026-12-12 擁有者決定）

- `check_briefing` 改預設開：registry 預設 true、first_run_config 開；既有安裝未存此列即視為開。
- 移除 `heartbeat.check_preview`：registry 項目、Config 欄位、設定頁開關、preview 檢查（domain/heartbeat 的 preview finding 與其提示）。行事曆排程只經由簡報送出；關掉簡報就沒有預告。
- `heartbeat_notices` 既有 `preview` 列保留，kind CHECK 不動。
- migration：新 `Migrate<ts>`，`db.Transaction` 內 `DELETE FROM app_settings WHERE key = 'heartbeat.check_preview';`，0 列不算錯、可重跑；寫法比照 1797000000（dev:dba 2026-12-11 審過的刪設定列）。回滾靠自動備份。
- 設定 API 不回傳也不儲存 `check_preview`；舊頁面帶了就忽略不報錯（比照 advice_send 移除）。
