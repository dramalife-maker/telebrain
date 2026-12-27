## Context

以 `main` 的 2256c42 讀到的現況：

- `Manager.StopTask` 先結束任務的 worker 與子 worker（`stopSessions`），再用 `Repository.EndTask(stopped)` 改狀態，條件是 `ended_at IS NULL`；然後送 `StoppedNotice` 給 PM、開始下一件排隊的任務。控制台任務頁與 `POST /api/studio-tasks/{id}/stop` 都走這裡，已結束的任務回 `stopped: false`。
- `StoppedNotice` 只有任務編號、標題與狀態，沒有步驟。
- `CoordinatorStudioTools` 是 `studio_list`、`studio_tasks`、`studio_send`。`studio_send` 用 `ClaimHandover` 綁定擁有者這個回合的 `H-` 編號，每回合最多 2 次。
- 狀態表 `TaskTransitions` 允許 `awaiting_report`（`running`，worker 已結束，沒有回報）停止成 `stopped`；之後 `studio_report` 依「Reports only for a task that waits for one」會被拒。
- `resumable` 只收 `failed`，而且最後一個 worker session 有 `interrupted` 事件的任務。`openQuestion` 從最後一筆 `asked` 事件還原沒回答的問題，跟任務怎麼結束無關。
- 任務頁的「停止」只在 `running`、`needs_you` 或還有 worker 在跑時出現。

## Goals / Non-Goals

**做的（in scope）**：協調者停任務；停掉的任務可以接續；排隊中的任務在畫面上可以停；等回報的任務不會被停掉；PM 知道停在哪一步。

**不做的（out of scope）**：協調者暫停、刪除、接續、標完成；停止前收尾；復原檔案；Telegram 按鈕；新的資料表或欄位。

## Decisions

### 協調者可以停任務

**Supersedes**: coordinator-studio-tools / 三個工具與誰拿得到

翻掉的只有「不給協調者停止」這一部分（該 change 的 proposal 決定 5 與 design 的 Non-Goals）。暫停、刪除照舊不給。擁有者 2026-12-26 決定。

- `studio_stop` 的參數：`task_id`、`owner_message_ids`（1 到 3 個 `H-` 編號）。誰拿得到、哪種回合能用、原話 24 小時內、一定要含開這個回合的那則，都跟 `studio_send` 相同。
- 次數分開算：brain 的 `ownerTurn` 多一個 `stops`，新方法 `ClaimStop(cited)` 比照 `ClaimHandover`，上限 5。停止與轉交互不佔次數，因為「這三件停掉，另外開一件」是一個合理的回合。
- 先檢查任務能不能停，再扣次數；檢查不過不扣，扣了之後才發現沒停成（worker 剛好先做完）就還回去。
- 不可信內容讀進來的回合（工作室通知、心跳、收件匣討論）呼叫不了，理由跟 `studio_send` 一樣。

### 停之前不問

工具說明寫明：剛好一件對得上就直接停，不要先問；對得上兩件以上，列出來問是哪一件，下一個擁有者回合再停。程式不判斷「對不對得上」，那是協調者看 `studio_tasks` 決定的；程式只收一個 `task_id`。

擁有者說錯的代價由「接續」吸收：停掉的可以接著做。

### 立刻停

沿用 `StopTask`，不加「正在停止」狀態。協調者與控制台走同一個方法，差別只在帶不帶擁有者的原話。

### 誰先結束 worker 誰算數

- 有 worker 在跑的任務：`stopSessions` 結束主 worker 時，如果 `EndSession` 說那個 session 已經被 `done` 結束，就不停任務，照常等 PM 回報。
- `awaiting_report` 的任務：從狀態表拿掉停止那一條。判斷方式是任務 `running`、沒有 worker session 在跑，而且任務這次開始之後最新的主 worker session 是 `done`。
- 剛從排隊變成 `running`、worker session 還沒存下來的任務不算 `awaiting_report`，可以停。
- `POST /api/studio-tasks/{id}/stop` 對 `awaiting_report` 回 409，訊息寫 worker 已做完、在等 PM 回報。已結束的任務照舊回 200 與 `stopped: false`。
- PM 開不起來時，這種任務停不掉；擁有者仍可以刪除。

### 停掉的任務可以接續

**Supersedes**: studio-pm-layout / 接續被重啟打斷的任務

翻掉的是「只有被重啟打斷的任務可以接續」。做法沿用同一條路：同一個端點、同樣的排隊與上限、同樣優先接回原本的 agent session。

- `resumable` 改成收兩種：`failed` 且最後一個主 worker 被重啟打斷；或 `stopped`。
- 提示分兩種開頭。被停掉的寫「擁有者把這件任務停掉了，現在要你接著做」，不寫程式重啟。
- 停在等擁有者回答的任務，用現有的 `openQuestion` 還原問題，回到「需要你」。
- 還沒開始就停掉的任務沒有 worker session，接續等於重新排隊，拿一般的 worker 提示。
- 狀態表加 `stopped --接續--> queued` 與 `stopped --接續--> waiting_no_worker`。

### PM 收到的停止通知

- `StoppedNotice` 加一行進度：`做到第 <n> 步（共 <m> 步）：<步驟>`。`<n>` 是第一個還沒做完的步驟；沒列步驟就寫 `還沒列步驟`；沒開始過就寫 `還沒開始就停止`。步驟是 worker 寫的，放進不可信區塊。
- 協調者停的，用 `copyOwner` 把擁有者的原話抄進工作室對話，再寫一則協調者訊息 `停止任務 #<id>「<標題>」`，跟停止寫在同一個交易。任務沒停成就都不寫。
- 通知叫 PM 把停在哪裡記進筆記，不要自己另開一件接手。

### `studio_stop` 回答什麼

- 停成：任務、工作室、做到第幾步、因為空出位子而開始的任務、之後可以在任務頁按「接續」。
- 沒停成：說是哪一種。已停止、已失敗、已標完成、等擁有者標完成、worker 已做完在等回報、沒有這件任務，各有一句。
- 標題與步驟經過不可信文字淨化。

## Risks / Trade-offs

- [協調者認錯任務] → 每次停止都附擁有者原話並留在工作室對話；停掉的可以接續；對得上兩件以上要先問。
- [正在做的那一步可能只做到一半] → 接續的提示叫 worker 先看已經改過的東西。檔案不自動復原，這是控制台停止本來就有的行為。
- [兩邊同時結束] → 以資料庫裡 worker session 的結束為準，不會同時有回報又是已停止。
- [`awaiting_report` 停不掉] → PM 一直交不出回報時，現有的提醒流程會把任務標成失敗；PM 開不起來時可以刪除。

## Migration Plan

- 不加 migration。`stopped` 的舊任務在升級後就能接續，因為 session、事件與步驟都還在；超過保留期限的本來就清掉了。
- 退版：舊版不認得 `studio_stop`，停掉又接續過的任務是一般的 `queued`／`running`，舊版照樣能跑。

## Open Questions

（無。擁有者 2026-12-26 選定：直接停、立刻停、停掉的可以接續、worker 做完等回報時停止不生效。）
