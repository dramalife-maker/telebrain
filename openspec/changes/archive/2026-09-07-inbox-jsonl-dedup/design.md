## Context

收訊路徑在 `catch_up: true` 與 gap 補洞時，同一 Telegram `message_id` 可能多次以 `NewMessage` 進入 `try_append_observed` → `append_record`。現行 `append_record` 一律 append，JSONL 出現重複列。實務檔案在白名單＋保留天數下通常不大，但每次寫入全檔掃描不可取。

## Goals / Non-Goals

**Goals:**

- 寫入對 `(chat_id 檔案內的 thread_id, message_id)` 冪等：已存在則不新增列
- 熱路徑 O(1) 查詢（per-chat 記憶體 set）；每 chat 至多在首次寫入時掃一次 JSONL 建索引
- 既有 `try_append_observed`／capture 閘門行為不變（白名單、mention 等）

**Non-Goals:**

- 清理既有 JSONL 裡已寫入的重複列（可另開 change 或手動）
- 監聽 `MessageEdited`、或同 id 更新正文（略過策略：保留首次內容）
- 旁路 SQLite／Bloom／只查檔尾 N 行
- 改 `catch_up` 預設或關閉離線回補
- 改 digest 候選邏輯（去重後自然受益）

## Decisions

### 去重鍵為 `(thread_id, message_id)`，範圍為單一 chat JSONL

同一群組不同 topic 的同 `message_id` 在 Telegram 不會衝突到需要跨 thread 合併；鍵含 `thread_id`（`None` 與有值分開）。`chat_id` 已由檔名分隔。

### 策略：已存在則略過（保留首次列）

重送內容相同或略有差異（含後續 edit 內容）一律不寫第二行。第一版不做 in-place 更新。

替代：rewrite 更新該列——拒絕於本 change（代價高）。替代：仍 append、讀取端取最後一列——拒絕（檔案持續膨脹）。

### 索引：程序內 per-chat `HashSet`，懶載入自 JSONL

維護結構（名稱可微調）例如 `SeenIndex`：`HashMap<chat_id, HashSet<(Option<String>, i64)>>`，或於 store 模組內私有靜態／注入的 `Arc<Mutex<...>>`。

- 某 `chat_id` 首次 `append`：若檔存在則逐行解析，將鍵插入 set；檔不存在則空 set
- `insert` 前若鍵已在 set → 回傳 `AlreadyPresent`（或 `bool false`），不寫檔
- 成功寫檔後將鍵 `insert` set
- Process 重啟後索引清空；下次碰該檔再懶載入

並發：收訊為單一 loop 為主；若未來多寫入端，用 `Mutex` 保護索引與「檢查＋寫入」臨界區，避免競態雙寫。

替代：每次 `find_record` 全檔掃——拒絕作熱路徑。

### 回傳語意讓呼叫端可觀測

`append_record`（或新函式 `append_record_deduped`）區分：

- 新寫入成功
- 因去重略過
- IO／解析錯誤

`try_append_observed`：略過時可回 `false` 或仍 `true`（表示「已處理」）——決策：**略過回傳 `false`（未新寫檔）**，與現有「未寫入回 false」一致；必要時用 `tracing::debug` 記略過，避免 warn 洗版。

## Implementation Contract

**Behavior**

- 同一 `(thread_id, message_id)` 第二次（含第 N 次）append 不增加 JSONL 行數。
- 不同 `message_id`（或不同 `thread_id`）仍各寫一列。
- 重啟後對檔內已有 id 再次 append 仍略過。

**Interface**

- Store 層公開去重 append API（擴充既有 `append_record` 或新增並讓 receive 改走新 API）。
- 去重結果可枚舉／bool 區分新寫與略過。

**Failure modes**

- 懶載入時單行 JSON 壞掉：跳過該行繼續建索引（或記 warn），不阻斷後續 append。
- 寫檔失敗：不把鍵插入 set（或寫入前不 insert，僅成功後 insert）。

**Acceptance**

- 單元測試：連續兩次相同 record → 檔案一行；不同 id → 兩行；先寫入、清記憶體索引（或新 index 實例）、再 append 同 id → 仍一行。
- `cargo test` 相關 inbox store／receive 測試通過。

**Scope**

- In：store 去重索引 + receive／capture 接線 + 測試
- Out：歷史檔清理、edit 更新、catch_up 開關

## Risks / Trade-offs

- [懶載入大檔短暫延遲] → 保留天數限制檔案成長；可接受
- [略過後丢失 edit 新正文] → 本 change 明示 Non-Goal；日後可加 MessageEdited
- [多程序同時寫同一 JSONL] → 現況單程序；不處理跨 process 鎖

## Migration Plan

- 部署後僅影響新寫入；舊重複列保留至人工清理或後續 change。
- 回滾：還原無去重的 append 即可。

## Open Questions

(none — 略過策略與索引方案已於對話確認)
