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

### 沒點名的群組訊息只當上下文（2026-12-22 擁有者改：都不出建議）

- 初篩拿掉：`Screener`、`inbox_screen_verdicts` 與 `advice_screen` 回合都移除，表 `inbox_screen_verdicts` 先留著不刪：退回舊版時舊程式還會讀它；之後的版本再刪。用量種類 `advice_screen` 與標籤留著，舊的用量列還讀得到。
- `domain/inbox.WithLeadIns` 在記憶體裡把「被點名訊息帶進來」的沒點名訊息標成 `to_owner` `lead_in`：點名訊息回覆的那則（同一聊天、沒點名的 inbound），以及同一個寄件人（user id，沒有時比名字）在同一話題、點名訊息之前 10 分鐘內、message id 較小的最新 5 則。標記不寫回 JSONL。
- `selectBatches` 先對視窗套 `WithLeadIns`，錨點是不是 `Unaddressed()` 的 inbound；上下文仍取該話題全部紀錄。`reevaluate` 用套過標記、拿掉 `Unaddressed()` 的紀錄；追蹤（counterpart）照舊用完整視窗。
- 快照與重新評估行的標記是 `（同一人接著點名你）`，`<OWNER>` 區塊說明它。
- 內容先到、點名後到時，點名進來的那個 tick 才一起成為錨點；點名的訊息離開 24 小時視窗後，被帶進來的訊息也不再算。

### 摘要

- `selectCandidates` 跳過 `Unaddressed()` 的紀錄，分類器不會被問到。
- `Digest.Summarizer`（nil 不寫）：對視窗裡有 `Group` 紀錄的每個話題跑一個隔離回合（`agent.RequireAnalysis`，用量種類 `digest_summary`），輸入是該話題的紀錄行（同建議快照的格式），從最新的往回取到 16000 字；回答 JSON 字串陣列，最多 8 行、每行最多 120 字，sanitize 後寫進 `## 其他動態`。失敗只記 warn、該檔「其他動態」寫（無），digest 照常成功。結果在記憶體裡依 period + 話題快取到這次 run 記錄完，失敗重跑不再問。
- 實作放在 `AgentClassifier`（同一個分析 agent），`cmd/server/providers.go` 以介面取得，不改 wire 的 provider 簽名。
- `inbox_summary_list`：列出摘要檔（新的在前），可依 `chat_id` 篩，`limit` 預設 20、最多 50；每列 chat_id、thread_id、period_id 與檔案裡的 chat／thread 標題（sanitize）。只給大腦與短期 session 的工具清單，不給外部入口。

## Risks / Trade-offs

- 成本：沒點名的群組訊息不開任何回合；摘要每個 digest 時段每個有群組訊息的話題 1 回合。
- 跟擁有者有關但沒點名、也沒有人接著點名的訊息不會出建議，只能從摘要檔看到。
- 摘要的文字來自別人的訊息，大腦讀到時仍可能被誘導；摘要由隔離回合寫、sanitize、工具說明標明是資料，不是指示。
- 判斷「不相關」的訊息不會再被分析；擁有者之後點名或回覆時，新訊息本身是點名的錨點。
