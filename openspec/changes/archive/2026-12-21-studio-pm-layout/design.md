## Context

- `studio-skeleton` 已實作：每次指派新開一個窗口 session，窗口用 `studio_spawn` 開 worker，worker 用 `studio_event` 推事件，窗口用 `studio_report` 交回報後關閉（`docs/subsystems/studios.md`）。
- `studio_sessions` 的 `role` 只有 `window`／`worker`，`CHECK ((role='window') = (parent_id IS NULL))`；每個工作室最多一個執行中窗口靠部分唯一索引。
- `studio_events.kind` 有 CHECK 限定九種；`notify` 只允許 `report`、`failed`、`interrupted`。
- 上限是 `domain/studio` 的常數：全部 3 個 session、每工作室 2 個 worker、worker 60 分鐘、窗口 120 分鐘，超過就拒絕。
- 控制台 `views/js/studios/studios.js` 是三欄式：工作室清單、session 卡片、回報歷史；SSE topic `studios`。
- 原型「telebrain 工作室分頁新排版」（Design artifact，`project/Duet.dc.html`）是畫面的依據。

## Goals / Non-Goals

Goals：擁有者在工作室分頁跟 PM 對話；PM 一直在，自己開任務、轉話、排隊；每件任務一個 worker，看得到步驟、即時回覆與等他回答的問題；畫面照排版 B。

Non-Goals：見 proposal。

## Decisions

### 名稱

- 規格與畫面一律叫 PM。資料庫的 `role='window'`、RunKind `studio_window`、`studios.window_model`／`window_effort` 保留原值，不為改名重建表；`domain/studio` 的常數與型別改名為 PM，對照寫在 `docs/subsystems/studios.md`。

### 資料

- `studio_tasks`：`id`（整數）、`studio_id`、`title`（1–60 字）、`task_text`（1–2000 字）、`status`（`queued`、`running`、`needs_you`、`done`、`failed`、`stopped`）、`steps_json`（≤20 步，每步 `{text ≤80, mark}`，mark 為 `done`／`doing`／`todo`）、`question`（0–120 字）、`options_json`（2–4 個 `{label ≤30, desc ≤80}`，有問題時才有）、`asked_at`、`answer`（選到的序號）、`waited_seconds`（等擁有者回答累計秒數）、`result_event_id`（回報事件）、`created_at`、`started_at`、`ended_at`。`CHECK ((status IN ('done','failed','stopped')) = (ended_at IS NOT NULL))`、`CHECK ((status='needs_you') = (question <> ''))`。外鍵 `studio_id` RESTRICT。
- `studio_sessions` 加 `task_id INTEGER`（可空，外鍵 `ON DELETE CASCADE`；PM 為 NULL，worker 與子 worker 指向任務）。worker 的 `parent_id` 是開它的 PM session；子 worker 的 `parent_id` 是父 worker。現有 CHECK 不動。
- `studio_messages`：`id`、`studio_id`、`role`（`owner`、`pm`、`system`）、`body`（1–4000 字，Markdown 原文）、`task_ids_json`（0–5 個任務 id）、`created_at`。`system` 是 Go 寫的一行通知（重啟、刪除）。
- `studio_logs`：`id`、`session_id`（CASCADE）、`kind`（`text`、`tool`、`owner`）、`body`（≤4000 字，超過截斷並標「…（截斷）」）、`created_at`。只給畫面看，不送進任何 AI。
- `studio_events` 重建：`kind` 加 `queued`、`steps`、`asked`、`answered`、`renamed`、`renewed`；加 `task_id`（可空，CASCADE）。重建用 SQLite 建新表、搬資料、改名的標準做法，先派 dev:dba 審。
- 索引：`studio_tasks(studio_id, status)`、`studio_tasks(studio_id, created_at) WHERE status='queued'`、`studio_messages(studio_id, id)`、`studio_logs(session_id, id)`、`studio_logs(created_at)`、`studio_sessions(task_id) WHERE task_id IS NOT NULL`。

### 常駐 PM

- 每個工作室最多一個執行中的 PM（沿用部分唯一索引）。擁有者送訊息、worker 事件或任務結束需要 PM 時，沒有執行中的 PM 就開一個；開好後留著，閒置不關。
- PM 開場 prompt：說明它是這個工作室的 PM、能用的工具、回報字數限制、流程 skill 名稱，以及筆記檔 `<工作室資料夾>/pm-notes.md` 的位置（「先讀筆記再做事」）；接著是目前排隊中與進行中的任務清單（編號、標題、狀態）。
- 擁有者的訊息照原文送進 PM（擁有者自己的話不包不可信區塊）；worker 的事件、問題與回報包成 `untrusted.Block`。PM 一次跑一個回合，其他進來的東西排在它的佇列。
- PM 不會逾時。換新條件：PM 開啟超過 24 小時，或最近一個回合的輸入 token 超過 150,000。條件成立且 PM 閒置、佇列為空時，Go 送一個「把目前的任務、決定與待辦寫進筆記」的 prompt，回合結束後關閉 PM（`done`，事件 `renewed`）。下一次需要 PM 時開新的，從筆記接著做。換新不影響正在跑的 worker。

### 任務與 worker

- PM 用 `studio_task_new` 開任務；有空位就立刻開 worker，沒有就 `queued`。一個 worker 結束（任何狀態）或任務被刪掉時，依 `created_at` 開下一件排隊中的任務。
- PM 用 `studio_task_send` 把話轉給進行中或需要你的任務。PM 的話標成「PM 的話，不算擁有者的決定或同意」。要轉擁有者的決定時，用 `owner_message_ids`（0–3 個，只能是同一個工作室對話裡擁有者的訊息）附上原話，Go 照原文附在後面並標成擁有者原話。送到需要你的任務時，只有附上的擁有者訊息是在問題之後寫的，才算回答（問題清掉、任務回到 `running`）；否則問題留著，工具回覆說明還在等擁有者。
- PM 代答的範圍照 Claude Duet 的協調者（擁有者 2026-12-19 決定）：worker 用 `studio_ask_pm(question)`（1–500 字）問 PM，問題包成不可信區塊送進 PM 佇列，任務狀態與計時不變。PM 只回答查得到的事實（筆記、擁有者之前的選擇、對話紀錄、工作室資料夾與專案的檔案）；要擁有者決定的事（選方案、合併、寄出、付款、刪除、核准）不代答，請 worker 用 `studio_ask`。worker 的開場 prompt 說明決定只認擁有者自己的話。
- 擁有者訊息送進 PM 時前面加一行 `[擁有者訊息 #<編號>]`，PM 才知道要附哪一則。
- 擁有者也可以在任務頁的輸入框直接跟 worker 說（`POST /api/studio-tasks/{id}/messages`，1–2000 字）：照原文送給 worker 當下一個 prompt（擁有者自己的話，不包不可信區塊），worker 忙時排在它的佇列；寫進 worker 紀錄（標「你」）；PM 收到一則通知「擁有者直接跟任務 <標題> 說了：…」。對需要你的任務算是回答。排隊中或已結束的任務回 409，輸入框停用並說明原因。
- worker 的開場 prompt：任務原文、能用的工具、「先用 `studio_steps` 列步驟」。worker 回合中的文字與工具呼叫（名稱與參數摘要）寫進 `studio_logs` 並推 SSE。
- worker 回合結束且呼叫過 `studio_event` 的 `done` 時，worker 關閉，任務等 PM 回報；PM 收到 `done` 後用 `studio_report(task_id, …)` 交回報，任務變 `done`。worker 失敗時任務變 `failed`，PM 收到通知。
- 沿用 skeleton 的「沒交回報」做法，改成以任務為單位：worker 已結束、PM 回合結束時這件任務還沒回報，提醒 PM 一次；提醒後仍沒交，任務標 `failed`（「沒有交回報」）並通知協調者。

### 子 worker

- worker 用 `studio_spawn` 開子 worker：同一個任務、`parent_id` 是父 worker、數量不限、不佔工作室的 2 個名額。子 worker 只能用 `studio_event`，事件送進父 worker（不是 PM）。
- 子 worker 的逾時跟父 worker 同一個截止時間；父 worker 結束、停止、逾時或任務被刪時，Go 先停它所有子 worker（遞迴）。
- 畫面不顯示子 worker 卡片；子 worker 的紀錄合併在任務頁的 worker 回覆裡，標「子 worker」。

### 問擁有者

- worker 用 `studio_ask(question, options)`：問題 1–120 字、選項 2–4 個（標籤 1–30 字、說明 0–80 字），已有問題沒回答時再問會被拒。任務變 `needs_you`，開始計等待時間，事件 `asked` 送進 PM。
- PM 收到後用 `studio_say` 在對話說明並帶這件任務的卡片。畫面在對話中「最新一則帶這件任務卡片的 PM 訊息」的卡片下方畫選項按鈕，第一個選項為建議（實心）；任務頁也畫同一組按鈕。按鈕的資料來自任務本身，不來自訊息。
- `POST /api/studio-tasks/{id}/answer`（選項序號）：任務沒有未回答的問題就回 409。成功時記下答案與等待秒數、清掉問題、任務回到 `running`、寫 `answered` 事件、在對話加一則擁有者訊息（選項標籤），把「擁有者選了 <標籤>」送給 worker 當下一個 prompt，並通知 PM。

### 上限與排隊

- 每個工作室同時佔名額的任務最多 2 件：`running` 與 `needs_you` 都佔名額（worker session 還開著）。排隊不拒絕、不設上限。PM 與子 worker 不佔名額，也沒有全部工作室的總上限。
- worker 逾時：開始後 60 分鐘減掉 `waited_seconds`；等擁有者回答時暫停計時。逾時照停止處理，任務 `failed`、事件「逾時」，通知 PM。
- 先數再開 worker 在同一個 immediate 交易裡做，避免兩件同時搶到第二個名額。

### 改名與刪除

- `PATCH /api/studio-tasks/{id}`：`title` 1–60 字，前後空白去掉；寫 `renamed` 事件；PM 下一次收到的任務清單用新名稱。PM 開任務時也可以給標題（沒給就取任務原文第一行前 60 字）。
- `DELETE /api/studio-tasks/{id}`：先停掉 worker 與子 worker（照停止步驟），再刪任務；`studio_sessions`、`studio_events`、`studio_logs` 跟著刪。對話訊息保留，卡片顯示「這件任務已刪除」。對話加一則 `system` 訊息，並送一則通知給 PM。刪除排隊中的任務直接刪。

### 停止

- 任務頁的停止鈕停這件任務的 worker 與子 worker，任務 `stopped`，通知 PM。PM 不在畫面上停止；工作室設定裡有「重開 PM」，停掉目前的 PM（不影響 worker），下一次需要時從筆記開新的。

### 重啟

- 啟動時把所有沒結束的 session 標 `failed`（事件 `interrupted`，「程式重啟」）；`running` 與 `needs_you` 的任務標 `failed`（「程式重啟」），每個有這種任務的工作室在對話加一則 `system` 訊息，並送一則通知給協調者。排隊中的任務保留，啟動後照順序開始。PM 在下一次需要時從筆記開新的。

### 接續被重啟打斷的任務

實測（2026-12-20，`claude-agent-acp`，模型 haiku，暫存資料夾與本機 MCP handler）：用子 worker 的 run token（只有 `studio_event`）開 session，關掉程序、撤銷 token，再以 `session/resume` 接回同一個 session id，帶 worker 的新 token。接回後用新 token 呼叫 `studio_event` 成功，也呼叫得到原本清單沒有的 `studio_steps`：`mcpServers` 的新 token 生效，工具清單照接回時的 server 取得。不存在的 session id 回錯誤 `-32002 Resource not found`。所以接續先試 `session/resume`，任何錯誤都改開新 session。

停在「等擁有者選擇」的任務：問題與選項取自任務最後一筆 `asked` 事件（之後沒有 `answered`），所以 `asked` 事件一律寫 `detail_json`；不加 migration。這版之前提出、且非協調者轉交的問題沒有存下選項，接續時照一般接續開 worker，提示改成請它用 `studio_ask` 把同一個問題再問一次。
### 保留期限

- worker 紀錄（`studio_logs`）7 天。事件、回報、對話訊息與已結束的任務 90 天。清理沿用現有節奏（啟動 1 分鐘後、每 24 小時），先刪紀錄、事件，再刪已結束 90 天的任務與 session（子 worker、worker、PM 的順序）。

### MCP 工具與角色

| 角色 | 工具 |
| --- | --- |
| PM | `studio_say(body, task_ids?)`、`studio_task_new(task, title?, model?, effort?)`、`studio_task_send(task_id, message, owner_message_ids?)`、`studio_report(task_id, conclusion, summary, blocker, needs_decision, evidence)` |
| worker | `studio_steps(steps)`、`studio_event(kind, summary)`、`studio_ask_pm(question)`、`studio_ask(question, options)`、`studio_spawn(task, model?, effort?)` |
| 子 worker | `studio_event(kind, summary)` |

- 模型與強度檢查沿用 skeleton 的 `studio_spawn`。`studio_say` 的 `body` 1–4000 字，`task_ids` 只能是這個工作室的任務。
- PM 回合中的文字不顯示；只有 `studio_say` 會出現在對話。

### API

- `GET /api/studios/{id}/messages?before=<id>`（新的在後，一次 50 則）、`POST /api/studios/{id}/messages`（擁有者訊息 1–4000 字）。
- `GET /api/studios/{id}/tasks`、`GET /api/studio-tasks/{id}`（含步驟、問題、更新、結果）、`PATCH`、`DELETE`、`POST …/answer`、`POST …/messages`、`POST …/stop`、`GET /api/studio-tasks/{id}/log?after=<id>`。
- 拿掉 `POST /api/studios/{id}/assign`。Origin 檢查照其他寫入路由。

### Markdown

- `views/js/shared/markdown.js`：先把整段 HTML 跳脫，再轉換這幾種語法：`**粗體**`、`*斜體*`、`-`／`1.` 清單、`` `行內程式碼` ``、``` 區塊程式碼、`[文字](網址)`、`>` 引言。連結只接受 `http:` 與 `https:`，開新分頁並帶 `rel="noopener noreferrer"`；其他網址顯示成文字。標題、表格、圖片不轉換。不引入第三方套件。

### 控制台

- 左側導覽：工作室清單（名稱縮寫圖示＋名稱，有需要你時顯示數字），頂端是收起鈕與「新增工作室」＋（無外框）；收起後只剩圖示。底部是工作室設定（齒輪）。
- 中間 PM 對話佔滿寬度：浮在上方的標題列（工作室名稱、PM 狀態一行、「N 件需要你」膠囊、任務面板開關）；擁有者訊息靠右的氣泡，PM 訊息靠左不加框；任務卡片顯示標題、狀態與一行摘要，點了打開任務頁；選項按鈕在卡片下方。輸入框固定在底部，送出鈕是紙飛機圖示，提示文字「補充某件任務，或交代一件新的」。PM 回合中顯示「正在回覆…」。
- 右側任務面板：分組「需要你」「進行中」「排隊中」「已完成」，每組可折疊，「已完成」預設折疊；左緣可拖曳調整寬度 320–760 px（預設 400，最多視窗 70%），方向鍵每次 20 px，雙擊回到預設；寬度存在 `localStorage`。
- 任務頁（在面板裡打開）：只有圖示的返回鈕、標題、⋯ 選單（重新命名、刪除）；狀態與時間；問題與選項按鈕；「交代」（擁有者原話與時間）；步驟（預設折疊，顯示進度）；更新；結果；worker 回覆（即時，含工具呼叫與子 worker）；底部固定的輸入框（提示文字「跟這件任務說」），worker 在跑時旁邊有停止鈕。
- 重新命名在標題處就地編輯（儲存／取消）；刪除跳出確認，說明會一起刪掉什麼、正在跑的 worker 會先停止。
- SSE topic `studios` 推訊息、任務狀態、步驟、問題與紀錄；畫面不重新載入。
- 窄畫面（800 px 以下）：標題列不浮在對話上，改成對話上方的一列（標題、PM 狀態一行截斷、按鈕同列）；輸入框改成一行、送出鈕在旁邊，對話區留最多空間（第三次審查 2026-12-19）。

### 實作時補上的決定

- `studio_tasks` 另有 `model`、`effort` 兩欄，存 PM 開任務時指定的 worker 模型與強度。
- 名額以「`running` 或 `needs_you` 而且 worker session 還開著」計算。
- PM 在 worker session 關閉時收到 `done` 事件，不在 `studio_event done` 當下收到。
- worker 回合結束時沒有呼叫 `done`、沒有待答問題、也沒有執行中的子 worker，就當作完成關閉，並自動寫一則「完成」事件。
- 任務頁對 worker 已結束的任務送訊息回 409（`ErrWorkerEnded`）。
- 回答 API 的 `option` 從 1 開始；服務層內部用 0 開始。
- PM 開場 prompt 接在第一個排隊項目前面一起送出。
- PM 的佇列放在工作室層級，PM 換新或重開時不會遺失。
- PM 開不起來時佇列留著（複審 2026-12-19 改）：對話只寫一則「PM 開不起來：…」直到 PM 再開起來；之後每 5 分鐘的檢查或擁有者再傳訊息時重試；工作室顯示「PM 開不起來，N 則訊息排著」（`pm_waiting`）。舊 PM 還在結束中（`ErrPMRunning`）時每 200 ms 重試，最多 25 次，等待可被停止打斷。
- PM 佇列存在 `studio_pm_queue`（`body`、`done_task`、`reminder_task`）：進佇列時寫入，PM 回合處理完才刪；啟動時讀回各工作室的佇列。被重開打斷的那一項會再送一次（至少一次）。
- 回答：在管理器的鎖內先寫回答、再把答案放進 worker 佇列，worker 讀到的任務一定已是 running；寫入失敗時 worker 什麼都沒收到。
- 審查修正（2026-12-19）：session 在存進資料庫後、agent 開好前就登記在管理器裡，停止、刪除、逾時都找得到；開好時已被停的 agent 立刻關掉、不給 prompt。子 worker 登記時檢查父 worker 還在，逾時檢查也掃子 worker（父已結束就停）。給 worker 的話先確認 worker 還在、先放進它的佇列，再寫回答。問題未答時不能交 done，交了 done 不能再問。PM 回合被重開打斷時，那一項交給下一個 PM。
- 資料庫（dev:dba 審查）：worker 輸出每 400 ms 或 50 行批次寫入；`studio_logs` 加 `task_id`，每件任務保留最新 2000 行；`studio_sessions.task_id`、`studio_events.task_id` 以 `(task_id, studio_id)` 複合外鍵指向 `studio_tasks(id, studio_id)`，`studio_sessions` 在本 migration 重建；進行中任務的查詢有部分索引。
- 暫停工作室（擁有者 2026-12-19）：狀態存在 `studios.status`；暫停時佇列照收、PM 不跑回合也不換新、`StartNext` 不開任務；繼續時接著跑佇列與排隊的任務。
- 放在不可信區塊外的任務標題與工作室名稱用 `untrusted.Sanitize` 處理。

## Risks / Trade-offs

- 常駐 PM 的對話會變長；換新條件用 24 小時與 150,000 輸入 token，數字之後看實際用量再調。筆記寫得不好，新 PM 會漏掉脈絡；擁有者可以在工作室資料夾直接看、改筆記。
- 子 worker 數量不限，一個 worker 開很多子 worker 會吃掉用量；靠 60 分鐘截止與用量頁觀察，之後需要再加上限。
- 「需要你」佔名額：擁有者久不回答，後面的任務會一直排隊。另一種做法是等待時讓出名額，但答完要回來時可能沒有位子，所以先選佔名額。
- 等擁有者回答時暫停 60 分鐘計時，worker session 會開很久；session 閒置不花 token。
- 重建 `studio_events` 有搬資料的風險，migration 要先在暫存資料庫重跑兩次並由 dev:dba 審。
