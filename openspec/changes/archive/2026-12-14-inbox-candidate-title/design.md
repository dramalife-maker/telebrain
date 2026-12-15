## Context

- 摘要流程 `digest.run`：`selectCandidates` 呼叫分類器（`services/inbox/classifier.go`，目前只回 yes/no）→ `SaveDigest` 在一個交易內 upsert 候選並推進 watermark → `Confirm.Send` 送清單。分類結果只在記憶體中，候選列在 `SaveDigest` 才建立。
- 從候選加入待辦：`AddCandidate.Handle` 用 `TodoTitle(origin)`，即 `TodoContent` 的第一行 `[inbox] 聊天名稱 (id)`。
- 從建議 `Ensure` 建立的候選沒有分類結果。
- dev:dba 已審（APPROVE WITH CHANGES，已併入）。

## Goals / Non-Goals

**Goals:** 候選有 AI 短標題；清單與待辦標題用它；沒有時有乾淨的退路。

**Non-Goals:** 回填舊候選、改待辦內文格式、改 `label` 欄位內容、為建議路徑另外請 AI 產生標題。

## Decisions

### 分類器回傳標題

分類提示改為：是待辦時第一行 `yes`、第二行給一個 1–40 字的繁體中文短標題（說明要做什麼，不抄原文）；不是時只回 `no`。解析：第一行仍決定 yes/no（沿用既有「無法解讀重試一次」）；標題缺漏或無法解讀只視為沒有標題，不得讓 `selectCandidates` 走錯誤路徑（錯誤路徑會讓整次摘要 `AnalysisFailed` 並卡住 watermark）。訊息內容仍以 `untrusted.Block` 包住當資料。

### 候選標題欄位

`selectCandidates` 改回傳「紀錄＋標題」；`buildConfirmList`、`newCandidate` 從那裡取。`domain.NewCandidate`、`domain.Candidate`、`models.InboxCandidate` 加 `Title *string`，`candidateOf` 對應；`upsertCandidate`、`ensureCandidate` 欄位加 `title`，衝突時 `title = COALESCE(excluded.title, inbox_candidates.title)`。

`NewCandidate.Normalized()` 是唯一關卡：換行與控制字元換成空白、trim、截 40 個 rune、空字串變 nil（CHECK 失敗會讓整個 `SaveDigest` 回滾、每次重試都失敗）。

migration（`ensureColumns`，可重跑）：

```go
{"inbox_candidates", "title",
 "TEXT CHECK (title IS NULL OR (length(title) BETWEEN 1 AND 40 AND title = trim(title)))"}
```

`1797500000_add_inbox_candidate_title.go`，`DependsOn` 為 commit 時 `version.go` 最後一個 migration（若 advice-todo-sync 的 1797400000 已合併就指向它）。`schema.sql` 在 `thread_title` 後加同樣的欄位定義。不回填、不加索引、不動 `label`。

### 清單顯示

`buildConfirmList` 有標題時 entry 文字為「[聊天] 寄件人: 標題」（標題取代訊息片段），否則維持原本的 label。

### 待辦標題

新增 domain 函式 `CandidateTodoTitle(title, chatTitle *string)`：有標題用標題；否則 `<聊天名稱> 的訊息`；聊天名稱也沒有時 `收件匣訊息`。`AddCandidate.Handle`（Telegram 按鈕與控制台共用）改用它。`AdviceTodo` 在建議沒有 AI 標題時也改用它（取候選或紀錄的聊天名稱）。`TodoContent` 與內文格式不變。

## Implementation Contract

- 驗收：分類器解析測試（yes＋標題、yes 無標題、no、標題過長或多行）；`SaveDigest` 帶 100 字與多行標題不失敗；migration 測試（既有列為 NULL、重跑無錯、41 字與空白標題被 CHECK 拒絕）；從候選與建議加入待辦的標題測試；清單顯示測試。全部用暫存資料庫，不得真的發 Telegram 訊息。
- 範圍外：Non-Goals 所列。

## Risks / Trade-offs

- [分類提示變長、每則多產幾個字] → 只在判斷為 yes 時產生，成本小。
