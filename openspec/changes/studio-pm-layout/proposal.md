## Why

`studio-skeleton` 上線後，擁有者 2026-12-18 想把工作室分頁照 Claude Duet 的做法重新規劃：工作室像一個專案頻道，有一個一直在的 PM（原本叫「窗口」）陪他討論、分派任務；每件任務各開一個 worker session，像 Claude Duet 的 thread。擁有者在可點的原型「telebrain 工作室分頁新排版」選了排版 B，並逐一留言調整了畫面。

擁有者的決定（2026-12-18，在任務對話與原型留言裡）：

1. 排版用 B：PM 對話佔滿寬度，任務列表從右側打開（需要你／進行中／排隊中／已完成）。左側工作室清單可以收起。
2. 「窗口」改叫 PM。
3. 每個工作室一個常駐 PM；每件任務一個 worker session。PM 依內容判斷擁有者的話是在補充某件任務還是交代新任務，不確定就問，不用兩個按鈕。
4. PM 先列計畫：worker 有列步驟的工具，任務頁看得到步驟。
5. 擁有者可以點進任務看 worker 目前的回覆內容（即時）。worker 對話原文存 7 天。
6. 任務同時跑，每個工作室最多 2 件，滿了排隊。PM 不算在上限裡，也沒有全部工作室的總上限。
7. PM 在工作室資料夾記筆記，定期換新（對話太長或每天），換新後與重啟後都從筆記接著做。
8. worker 可以再開 telebrain 的子 worker，不用特別限制；畫面不顯示子 worker（只在該 worker 的回覆內容裡看得到）。
9. 原型留言調整出的五個小功能：任務改名、刪除任務（先確認）、用訊息下方的按鈕回答 worker 的問題、訊息支援部分 Markdown、任務面板寬度可拖曳並記住。

## What Changes

- **PM 對話**：工作室分頁中間是擁有者與 PM 的對話。擁有者的訊息靠右，PM 的訊息靠左；PM 的訊息可以帶任務卡片。對話存在資料庫，重新整理後還在。
- **常駐 PM**：取代「每次指派新開一個窗口」。PM 在需要時開啟、一直留著，沒有 120 分鐘逾時；跑滿 24 小時或對話太長時，先寫好筆記再換新。指派 API 與「已有窗口在跑回 409」拿掉。
- **任務**：新資料 `studio_tasks`。PM 用工具開任務、把擁有者的補充轉給某件任務；每件任務一個 worker session。任務狀態：排隊中、進行中、需要你、已完成、失敗、已停止。
- **步驟**：worker 用工具列出並更新自己的步驟（✓ 完成、✱ 進行中、○ 未開始）。
- **問擁有者**：worker 用工具提出一個問題與 2 到 4 個選項。任務進入「需要你」；PM 對話裡那件任務的卡片下方、任務頁都出現選項按鈕。擁有者按下後，答案送給 worker，對話多一則擁有者的回覆。
- **子 worker**：worker 可以開子 worker，數量不限；停止 worker 會連子 worker 一起停，子 worker 的時間算在父 worker 的 60 分鐘裡。畫面不顯示子 worker 卡片。
- **上限**：每個工作室同時最多 2 件任務在跑，多的排隊、依序開始，不再拒絕；PM 與子 worker 不算；拿掉全部工作室 3 個 session 的上限；worker 60 分鐘不變，等擁有者回答的時間不算。
- **worker 回覆內容**：worker 與子 worker 的文字與工具呼叫存成紀錄，保留 7 天，透過 SSE 即時推到任務頁。
- **改名與刪除**：任務可以改名；刪除前先確認，會先停掉 worker 與子 worker，再刪掉任務的步驟、更新與 worker 紀錄。
- **Markdown**：PM 訊息、worker 的更新與回覆用自己寫的小型 renderer 顯示粗體、斜體、清單、行內與區塊程式碼、連結、引言；其他 HTML 一律跳脫。
- **畫面**：改成排版 B 與原型留言的細節（見 design「控制台」）。任務面板寬度存在瀏覽器（localStorage），不進資料庫。
- **回報**：PM 每件任務交一則回報，欄位與字數限制不變，仍送給協調者；同一則也顯示在任務頁的「結果」。

## 我先定的做法（擁有者沒特別說，可以改）

- PM 對話與已結束的任務保留 90 天，跟事件與回報一樣；worker 紀錄照決定 5 保留 7 天。
- PM 換新條件：開啟超過 24 小時，或最近一個回合輸入超過 150,000 token。
- 「需要你」的任務繼續佔名額，等擁有者回答的時間不算進 60 分鐘。
- 每件任務的回報仍照決定 6 送給協調者；「需要你決定」仍由協調者在主對話問。
- 重啟時正在跑的任務標成失敗，不自動重跑（避免重做有副作用的步驟）；排隊中的照順序開始。
- 工作室設定多一個「重開 PM」，PM 卡住時用，不影響 worker。

## Non-Goals

- 任務頁直接跟 worker 說話的輸入框（見「待確認」）。
- Mini App 與 Telegram 的工作室畫面。
- 改變回報送給協調者的方式、權限閘門、AI Provider 與專案的設定。
- 每日 token 提醒、暫停整個工作室（仍是之後的步驟）。

## 待確認

- 任務頁要不要留一個直接跟這件任務的 worker 說話的輸入框（和停止鈕放在一起）？原型目前有這個輸入框，擁有者還沒決定。這個提案先不寫進規格；擁有者決定留下時，另外補一個需求（送出的話直接成為 worker 的下一個 prompt，PM 收到一則通知）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：PM 對話、常駐 PM、任務與排隊、步驟、問擁有者、子 worker、worker 紀錄、改名、刪除、Markdown、新版工作室分頁。

## Impact

- 前置：`studios` 規格要等 `studio-skeleton` 封存後才在 `openspec/specs/` 裡；本變更的 MODIFIED／REMOVED 都對著 `studio-skeleton` 的需求寫。封存順序：`ai-usage-page` → `studio-skeleton`（它的 5.6 擁有者實跑還沒勾）→ 本變更。`spectra validate` 抓不到這種相依，要到封存時才會失敗。
- Affected specs: studios
- Affected code:
  - 領域：`domain/studio`（任務、訊息、紀錄、步驟、問題與選項的型別與限制；上限與排隊規則）
  - 資料：新 migration 建 `studio_tasks`、`studio_messages`、`studio_logs`，`studio_sessions` 加 `task_id`，重建 `studio_events` 放寬 `kind` 並加 `task_id`；`database/repository/studio.go`
  - 服務：`services/studio`（常駐 PM、換新、排隊、問答、子 worker、刪除、清理、重啟）；`services/mcp/studio.go`（新工具與角色授權）
  - API：`controllers` 的工作室路由（對話、任務、改名、刪除、回答、紀錄）
  - 畫面：`views/js/studios/` 重寫、`index.html` 的 `#view-studios`、新的 Markdown renderer 與測試
  - 文件：`docs/subsystems/studios.md`、`CHANGELOG.md`
