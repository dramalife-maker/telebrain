## Why

工作室上線後，派工只能由擁有者在控制台的工作室分頁直接跟 PM 說；協調者（主場的大腦）只會收回報，沒有工具把事情交給工作室。`studio-skeleton` 把協調者的 `studio_assign` 列為之後的步驟（「第一步只從控制台指派」）。

擁有者 2026-12-19 想照 Claude Duet 的做法：他在 telebrain 主場講話，由協調者自己判斷交給哪個工作室，附上他的原話給 PM；PM 照樣判斷是開新任務還是接著討論，結果再回到協調者。工作室分頁留著，給他想直接找 PM 時用。

擁有者的決定（2026-12-19，在主場對話）：

1. 給協調者三個工具：`studio_list`（唯讀）、`studio_send(studio_id, text, owner_message_ids)`、`studio_tasks(studio_id?, task_id?)`（唯讀）。
2. `owner_message_ids` 是擁有者在主場（協調者對話）說的話的編號，不是工作室裡的；最多 3 則，telebrain 照原文抄給 PM，協調者改不了。
3. PM 判斷新任務或接著討論的方式不變。
4. 協調者拿得到任務編號：`studio_tasks` 列表、回報、`studio_send` 之後的結果。
5. 不給協調者：停止、暫停、刪除（留給擁有者在工作室分頁按），以及替擁有者回答 worker 的問題（協調者在主場問擁有者，再用 `studio_send` 轉他的原話）。
6. `studio_send` 一定要附擁有者在主場的原話（擁有者 2026-12-19 11:48 UTC 選「一定要附」）：至少 1 則、24 小時內，沒附就拒絕。

## What Changes

- **主場訊息編號**：主場現在的訊息沒有存下來，大腦看到的前綴只有 `[chat_id=… thread=…]`，協調者沒有可以引用的編號。新增 `home_messages`：擁有者（`chat.admin_id`）在主場自己寫的每則訊息存一筆，編號 `H-<n>`，前綴改成 `[chat_id=… thread=… msg=H-<n>]`。轉寄的訊息、別人的訊息、指令不給編號。
- **`studio_list`**：列出工作室的編號、名稱、用途、是否暫停、PM 是否開不起來、進行中／排隊／需要你的件數。
- **`studio_send`**：把協調者的話與擁有者的 1 到 3 則主場原話交給工作室的 PM，成為 PM 的下一個項目。協調者的話標成「協調者的話，不是擁有者的決定」；擁有者的原話照原文、標成擁有者自己的話，同時存進工作室對話成為擁有者訊息（保留他當初說的時間），PM 之後可以用 `studio_task_send` 的 `owner_message_ids` 轉給 worker。
- **`studio_tasks`**：不帶參數列出所有工作室還沒結束與最近結束的任務；帶 `studio_id` 只列該工作室；帶 `task_id` 看一件任務的狀態、步驟、等擁有者回答的問題與選項、回報。
- **PM 的結果回到協調者**：PM 處理完一則協調者轉交的項目後，telebrain 送協調者一則系統通知：這回合開了或接著做了哪些任務（編號、標題、狀態）與 PM 用 `studio_say` 說的話。協調者的 `studio_send` 回傳轉交編號，任務編號從這則通知拿。
- **需要你**：由協調者轉交而開的任務，worker 用 `studio_ask` 問擁有者時，也送一則通知給協調者，由它在主場問。
- **回報通知帶編號**：回報與失敗通知加上工作室編號 `W-<n>` 與任務編號，協調者可以直接用 `studio_tasks` 查。
- **控制台**：工作室對話顯示協調者的轉交（靠左，標「協調者」），抄過來的擁有者原話顯示成擁有者訊息並標「主場」與當初的時間。

## 我先定的做法（擁有者沒特別說，可以改）

- 協調者只能在擁有者訊息開的主場回合裡轉交，系統通知的回合（例如讀工作室回報）不能轉交。
- 只有主場的對話能用 `studio_send`；`studio_list`、`studio_tasks` 給常駐的大腦 session（主場與話題）。短期 agent、心跳、簡報、收件匣討論、同事群組、工作室自己的 session 都沒有這三個工具。
- 工作室暫停或 PM 開不起來時，`studio_send` 照樣收下排隊，回傳說明狀態。
- PM 處理轉交的結果每次都回報協調者，就算 PM 沒開任務也沒說話（通知寫「PM 沒有開任務也沒有回話」）。這會讓主場多一個靜默回合。
- 只有協調者轉交而開的任務，worker 的問題才通知協調者；擁有者自己在工作室分頁交代的任務照舊只在控制台問。
- 主場訊息保留 90 天；附件只記「有附件」與檔名，不抄檔案（工作室看不到主場的暫存檔）。
- `studio_tasks` 列表最多 30 件：還沒結束的全部，加上 3 天內結束的。

## Non-Goals

- 協調者停止、暫停、刪除任務，或替擁有者回答 worker 的問題。
- Telegram 上直接顯示工作室對話或按鈕回答 worker 的問題。
- 話題（topic）裡的訊息編號與從話題轉交。
- 收件匣、排程、心跳把事情交給工作室。

## Capabilities

### New Capabilities

- `home-message-ids`：擁有者在主場的訊息存下來並給 `H-<n>` 編號，讓協調者引用。

### Modified Capabilities

- `studios`：協調者的三個工具、轉交進 PM 對話、PM 結果與問題回到協調者、回報通知帶編號、控制台顯示轉交。

## Impact

- 前置：`studios` 規格要等 `studio-skeleton` 與 `studio-pm-layout` 封存後才在 `openspec/specs/`；本變更的 MODIFIED 對著 `studio-pm-layout` 的需求寫。封存順序：`ai-usage-page` → `studio-skeleton` → `studio-pm-layout` → 本變更。
- Affected specs: studios, home-message-ids（新）
- Affected code:
  - 領域：`domain/chat`（轉寄旗標）、`domain/entityref`（`H` 前綴）、新 `domain/homemessage`；`domain/studio`（訊息角色 `coordinator`、擁有者訊息的來源與原始時間、任務的來源、新事件、prompt）
  - 資料：新 migration 建 `home_messages`；`studio_messages` 加角色 `coordinator`、`home_message_id`、`said_at`；`studio_tasks` 加 `source_message_id`；`studio_events` 加新種類
  - 服務：`services/telegram`（標記轉寄）、`services/brain`（存主場訊息、前綴、正在跑的回合是否由擁有者訊息開的）、`services/studio`（轉交、處理完的結果、問題通知）、`services/mcp`（三個工具與授權）
  - 畫面：`views/js/studios/studios.js` 顯示協調者轉交與主場原話
  - 文件：`docs/subsystems/studios.md`、`docs/subsystems/mcp.md`、`docs/subsystems/brain.md`、`CHANGELOG.md`
