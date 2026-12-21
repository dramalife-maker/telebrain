## Context

`domain/inbox.ShouldCapture` 丟掉沒點名擁有者的群組訊息。下游（建議分析、群組重新評估、摘要分類）都把收進來的 inbound 當成要分析的對象：每則未被批次擁有的 inbound 都是建議錨點，摘要分類器會問每則 inbound 是不是請求。直接全收會讓每則閒聊都開一次分析回合。

擁有者 2026-12-21 的決定：全收、沒點名的先篩再分析、摘要檔加 AI 內容摘要（這次一起做）、主對話直接搜尋群組原文不在範圍內。

## Goals / Non-Goals

**Goals:**

- 白名單群組訊息全部進 JSONL，點名的仍分得出來。
- 沒點名的訊息只有被判斷跟擁有者有關時才開建議分析，成本有上限。
- 群組內容以摘要檔的形式成為大腦可讀的背景知識。

**Non-Goals:**

- 大腦或外部 AI 直接讀群組原文。
- 改動私訊、擁有者自己發的訊息或追蹤（counterpart）的判斷方式。

## Decisions

### 收訊

`ShouldCapture` 不再丟群組訊息；`ToOwner` 照舊算（mention > reply > alias）。`Record.Group` 由 `Observed.IsGroup` 寫入（`omitempty`，舊紀錄沒有）。`Record.Unaddressed()` 是 inbound、`Group` 為真且 `ToOwner` 為 nil。舊紀錄沒有 `group`，視為不需要篩，因為舊版只收點名的群組訊息。

### 初篩

- 存在新表 `inbox_screen_verdicts (chat_id, message_id, relevant, judged_at)`，主鍵 `(chat_id, message_id)`；群組 message id 在同一 chat 內唯一。保留 48 小時（建議視窗 24 小時的兩倍），每次建議 tick 刪掉更舊的。
- `AdviceRunner.screen` 在建議 tick 裡、分析之前跑，只在建議開啟且收件匣 active 時跑；`Screener` 或 `Screens` 為 nil 時不篩，沒點名的群組訊息永遠不是錨點。
- 每 tick 最多 3 回合（`MaxScreenPerTick`）；每回合取一個話題（chat + thread）最舊的最多 20 則（`MaxScreenBatch`）尚未判斷、可分析（有文字或照片）的沒點名訊息，話題依最舊一則的時間排序；另附該話題在第一則之前最多 10 則紀錄當前文。
- 提示詞：`<OWNER>` 區塊（同建議分析）＋要判斷的訊息編號 `[n]`、前文 `[前文]`，全部放在 `<UNTRUSTED_INBOX_MESSAGES>`。回答 JSON 陣列 `[{"id":n,"relevant":bool}]`。可讀的回答漏掉的編號記為不相關；整份讀不懂不記錄，同一批第三次讀不懂時整批記為不相關並寫 error log；回合沒有回答（agent 開不起來、逾時、用量用完）不記錄也不計次，留到下次，該話題下次排在其他話題後面。篩選失敗不讓 tick 失敗。
- 回合跑在分析 agent 的隔離 session（`agent.RequireAnalysis`，沒有 MCP、權限全拒），用量種類 `advice_screen`。

### 錨點與重新評估

- `selectBatches` 的錨點：inbound、未被擁有、可分析，且不是沒點名，或判斷為相關。上下文仍取該話題全部紀錄。
- `reevaluate` 用的視窗先拿掉「沒點名且未判斷為相關」的 inbound，群組觸發與單則重新評估都看不到它們。追蹤（counterpart）照舊用完整視窗，因為它依寄件人判斷。
- 尚未判斷的訊息要等下次 tick 判斷完才算數；超過每 tick 上限的積壓會晚一點進分析，24 小時沒判斷到就離開視窗。

### 摘要

- `selectCandidates` 跳過 `Unaddressed()` 的紀錄，分類器不會被問到。
- `Digest.Summarizer`（nil 不寫）：對視窗裡有 `Group` 紀錄的每個話題跑一個隔離回合（`agent.RequireAnalysis`，用量種類 `digest_summary`），輸入是該話題的紀錄行（同建議快照的格式），從最新的往回取到 16000 字；回答 JSON 字串陣列，最多 8 行、每行最多 120 字，sanitize 後寫進 `## 其他動態`。失敗只記 warn、該檔「其他動態」寫（無），digest 照常成功。結果在記憶體裡依 period + 話題快取到這次 run 記錄完，失敗重跑不再問。
- 實作放在 `AgentClassifier`（同一個分析 agent），`cmd/server/providers.go` 以介面取得，不改 wire 的 provider 簽名。
- `inbox_summary_list`：列出摘要檔（新的在前），可依 `chat_id` 篩，`limit` 預設 20、最多 50；每列 chat_id、thread_id、period_id 與檔案裡的 chat／thread 標題（sanitize）。只給大腦與短期 session 的工具清單，不給外部入口。

## Risks / Trade-offs

- 成本：初篩每 tick 最多 3 回合，加上相關訊息帶來的建議分析（仍受每 tick 3 批上限）；摘要每個 digest 時段每個有群組訊息的話題 1 回合。
- 摘要的文字來自別人的訊息，大腦讀到時仍可能被誘導；摘要由隔離回合寫、sanitize、工具說明標明是資料，不是指示。
- 判斷「不相關」的訊息不會再被分析；擁有者之後點名或回覆時，新訊息本身是點名的錨點。
