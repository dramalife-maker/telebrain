## Context

建議的類型存在 `result_json.kind`（`action`／`fyi`，沒有就是 `action`），由初次分析決定，重新評估不改，擁有者可用 `POST /api/inbox/advice/{id}/kind` 或討論裡的 `inbox_advice_propose` 切換，連結待辦時強制改成 `action`。重新評估只看同一個話題（`source_chat_id` + `source_thread_key`）最近 24 小時的新紀錄；新的建議只從收進來（inbound）的訊息產生。收錄的紀錄（`domain/inbox.Record`）只有寄件者的顯示名稱 `from`，沒有使用者 id。

## Goals / Non-Goals

Goals：擁有者在等別人回應的事有自己的類型、自己的清單分組、會被重複提醒直到結案，對方在任何看得到的聊天回覆時會被發現。

Non-Goals：見 proposal。

## Decisions

### 類型與資料

- `domain/inbox.KindTrack AdviceKind = "track"`；`AdviceKind.Valid()` 接受三種。
- `result_json.tracking`（`AdviceTracking`）：`waiting_on`（等誰，顯示用，1–40 字）、`waiting_for`（等什麼，1–100 字）、`due_date`（`YYYY-MM-DD` 或 null）、`since`（開始等的時間，`+08:00`）、`counterpart_ids`（對方的 Telegram 使用者 id，0–5 個，系統填）。kind 是 `track` 時必須有 `tracking`；其他 kind 不帶。分析與重新評估只給 `waiting_on`、`waiting_for`、`due_date`；`since` 由系統寫入轉成追蹤的時間；`counterpart_ids` 由系統從這則建議擁有的 inbound 紀錄取寄件者 id。
- 手動切成 `track` 時沒有分析給的 `tracking`：`waiting_on` 用最新一則擁有的 inbound 紀錄的 `from`，`waiting_for` 用標題，`due_date` null。擁有者可在詳情裡改這三欄（`POST /api/inbox/advice/{id}/tracking`）。
- 從 `track` 切走時保留 `tracking` 在 `result_json` 裡但不再讀，下次切回時沿用。
- 新欄位 `inbox_advice_batches.track_next_remind_at`（TEXT `+08:00`，可空）：下一次提醒時間；不是追蹤或已結束時為 NULL。

### 寄件者 id

- `userclient.Observed` 與 `Record` 加 `from_id`（int64，可空）：live gotd 連線取 `FromID` 的使用者 id，測試 feed 讀 `from_id` 欄位。舊紀錄沒有，比對時當作不認得。
- 私訊的對方 id 也就是聊天 id；群組靠 `from_id`。

### 進入追蹤

- 初次分析：HOW TO DECIDE 加一條「對方承諾之後回覆或交付（例如我晚點回你、週五前給報價），而擁有者要等到它才能往下走 → suggest kind `track`」，並寫明通知、公告這類會自己送到的資訊不是追蹤。`track` 結果要有 summary 與 `tracking`；next_step、questions、reply_draft 可空。
- 重新評估：在 `ReevalWithReply`（擁有者有新回覆）多一個決定 `track`，條件是擁有者回了對方，但這件事還在等對方（擁有者提問、交代、或對方說晚點回）。現有 `resolved` 的「擁有者回答了對方的問題」規則前面加一句：擁有者的回覆本身又在等對方回答時用 `track`，不用 `resolved`。`track` 決定帶 `tracking`，其他內容欄位照 `update`。
- 手動：類型標籤輪流 `action` → `fyi` → `track` → `action`。

### 追蹤中的重新評估

- 追蹤中的建議被重新評估時，prompt 說明它在等誰、等什麼。允許的決定：
  - `resolved`：對方給了等的東西，或回覆後已沒有要等的。
  - `update` 並帶 kind `action`：對方的回覆需要擁有者回應或處理（轉回待辦，`tracking` 保留不讀）。
  - `update`（kind 不變）：還在等，但等的內容或期限變了。
  - `unchanged`：不是等的回覆。
  - 擁有者自己又補了一句仍在等：`unchanged` 或 `update`。
- 原本「Inbound-only re-evaluation cannot resolve」對追蹤中的建議不適用：追蹤就是在等對方，對方的回覆可以結案。

### 對方在別處回覆

- 每個 advice tick，對每個追蹤中的建議，在最近 24 小時的紀錄裡找 `from_id` 屬於 `counterpart_ids`、時間在 `since` 之後、不在原話題、而且還沒被這則建議看過（既有 watermark 只管原話題；跨聊天看過的紀錄記在 `result_json.tracking.seen`，最多保留最新 50 個 `<chat>:<message>` 鍵）的 inbound 紀錄。有的話用這些紀錄做一次單一建議重新評估（等級 `ReevalFollowUp` 但套用追蹤中的決定），與原話題的重新評估共用每 tick 3 則的上限。
- 不把別處的訊息歸給這則建議（`inbox_advice_inputs` 不變），所以那則訊息照常可以自己成為新建議；初次分析的「未結案建議」清單本來就列追蹤中的建議，對方在別處回的同一件事會被判成 `duplicate`。

### 提醒

- 時間：轉成追蹤時，有 `due_date` 就設 `track_next_remind_at` = 期限隔天 09:00；沒有就設 `since` + 48 小時。每次提醒送出後設 = 送出時間 + 48 小時。期限被 `update` 改了就依新期限重算（還沒過期才重算）。
- `services/inbox.TrackingReminder` 在 inbox step 每 tick 跑：找 `track_next_remind_at <= now` 的開放追蹤建議，一次最多 3 則，經統一投遞層送到 home（安靜時段延後到開放時間；主旨 `advice:<id>`，與其他提醒去重的規則照統一投遞層）。送出後才往後移 48 小時；送不出去往後延 1 小時，單筆失敗不影響同批其他則。
- 提醒文字：`⏰ 追蹤提醒 #A<id> <標題>`，下一行「你在等 <waiting_on>：<waiting_for>」，再一行「期限 <M/D> 已過」或「已等 <n> 天」。按鈕一列：`催`（`track:nudge:<id>`）、`再等`（`track:wait:<id>`）、`結案`（`track:close:<id>`）。只有 `chat.admin_id` 在該則提醒上按才回應，與既有建議按鈕同一套授權。
- 再等：`track_next_remind_at` = 按下時間 + 48 小時，移除鍵盤，回覆「好，<M/D> 再提醒你」。
- 結案：以 `handled` 略過（`DismissAdvice`），`track_next_remind_at` 清空，移除鍵盤。還原時若仍是追蹤，`track_next_remind_at` = 還原時間 + 48 小時。
- 結束追蹤（結案、resolved、轉成其他 kind、連結待辦、過期刪除）一律清空 `track_next_remind_at`，所以不會再提醒。

### 催

- 草稿：一次隔離分析（與重新評估同一個分析 agent、同樣的安全設定），輸入這則建議的內容、`tracking` 與原話題最近的紀錄，回一則催促文字（原對話語言，1–300 字）。系統在前面加 `（助理代問）`，並用自動代問的草稿檢查 `CheckAutoDraft` 的規則擋掉連結、聯絡方式、金額與未填欄位；沒通過就不給「送出」，只說草稿要到主控台改。
- Telegram：按「催」後 bot 回一則訊息，內容是草稿，按鈕「送出」（`track:send:<id>:<draft id>`）與「取消」。送出走 `command.SendAdviceOutbound`（回覆到原話題最新一則擁有的 inbound），記為 `manual` 送出；原本的 Origin 與 send token 檢查只適用主控台路由，Telegram 按鈕靠 admin_id 授權。草稿只存在記憶體（`TrackingDrafts`，30 分鐘到期），不寫資料庫；重啟或過期後要重按「催」。
- 主控台與 Mini App：詳情的「催」按鈕把草稿填進回覆框，用既有的送出按鈕送。
- 送出後追蹤照舊：不論從 Telegram、主控台或 Mini App 送出，`track_next_remind_at` = max(原值, 送出時間 + 48 小時)；期限還遠的不會被提前。
- `track:` 的每個按鈕都檢查 `chat.admin_id`；主場允許的其他使用者不能按（`送出` 會從擁有者帳號發訊息）。

### 畫面

- Telegram 建議通知：kind `track` 開頭 `【追蹤】`，摘要後加「等誰：…」「等什麼：…」「期限：M/D（週）」（沒有期限就不寫這行）。
- 主控台清單：`待確認`、`建議`、`追蹤中 <n>`、`已轉待辦`、`已過期`；追蹤中每列第二行是「等 <waiting_on> · 期限 M/D」或「等 <waiting_on> · 已等 <n> 天」。追蹤中的建議不算在 `pending_count`，不會被列為已過期。
- 詳情：類型標籤三態；追蹤的詳情顯示等誰／等什麼／期限（可編輯）與「催」「結案」。
- Mini App 清單：`待處理`、`追蹤中`、`已轉待辦`、`已過期`，行為同主控台。

### 同時修改

- 重新評估要等模型數秒到數十秒。寫入時以 SQL 條件比對評估開始時的 kind 與 `waiting_on`／`waiting_for`／`due_date`／`since`，不同就放棄這一則的結果，watermark 與 `seen` 不動，下一輪重新評估。
- `tracking` 不整包覆寫：看過的紀錄只改 `seen`；擁有者編輯只改三個欄位。沒有要移動提醒時不寫 `track_next_remind_at`。
- 別處回覆分析失敗不標看過，同一批最多試 3 次，次數只放記憶體，重啟後重算。
- 開始追蹤（kind、tracking、提醒時間）與觸發它的那一步（標記已送達、採用提議）在同一個交易。

### 追蹤與待辦互斥

- 有連結待辦（`inbox_advice_todos`，不看 `todo_ref`）的建議不能變成追蹤，檢查寫在開始追蹤的 UPDATE 條件裡。同一件事只由待辦或追蹤其中一邊提醒。
- 待辦造成的結案與重開都清空 `track_next_remind_at`。

### 我先做的決定（擁有者可改）

- 有期限的提醒：期限隔天 09:00 第一次，之後也每 2 天重複到結案（決定 5 只說「提醒一次要不要催」與「一直提醒到結案」，兩者合起來這樣解）。
- 結案 = 以「已處理」略過（可還原、不進習慣學習），不新增 resolved_by 值。
- 「催」的草稿只放記憶體，30 分鐘內要按送出。
- 跨聊天比對只看寄件者 id，舊紀錄沒有 id 就比對不到。

## Risks / Trade-offs

- 一直提醒到結案：擁有者不處理的追蹤每 2 天提醒一次，數量多時會吵。投遞層的安靜時段與每 tick 3 則上限擋住一部分；之後若太吵可加「每天最多 N 則追蹤提醒」。
- 跨聊天重新評估會多花分析次數：只有追蹤中的建議、而且對方真的在別處發了被收錄的訊息才跑。
- 群組裡對方沒回覆、沒標、沒提到擁有者別名的回覆收不到，追蹤會一直等，靠擁有者按結案。

## Migration Plan

- Migration：`inbox_advice_batches` 加 `track_next_remind_at TEXT`（可空）。既有列都不是追蹤，不回填。
- 回滾：靠自動的 migration 前備份；欄位留著不影響舊版。
