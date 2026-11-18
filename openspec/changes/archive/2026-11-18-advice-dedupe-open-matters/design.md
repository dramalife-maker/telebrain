## Context

主動建議（Advice）每 10 分鐘 tick 一次：先分析到期批次，再從近 24 小時的 Inbox 紀錄挑「未指派的 inbound」組新批次（每 tick 最多 3 批），送達主場後，operator 的 outbound 會觸發再判斷（resolved／update，編輯原通知）。

去重目前只靠 `inbox_advice_inputs` 的來源所有權（chat、thread_key、message_id）。對方追加的 inbound 不會觸發再判斷，規格也明訂「再判斷不取得新紀錄所有權，新 inbound 仍可進一般批次」，所以同一件事會被拆成多則建議。初次分析 prompt 也不知道既有建議。

## Goals / Non-Goals

**Goals:**

- 同一 chat／topic 有未結案建議時，對方追加訊息併入該建議（再判斷），不另開批次。
- 新訊息其實是另一件事時，仍能產生新建議（不被舊建議吞掉）。
- 不同話題但講同一件事時，由分析器判定為重複並不推播。

**Non-Goals:**

- 收件匣摘要候選與主動建議之間的跨功能重複。
- 清理既有歷史重複資料。
- inbound 觸發的 update 另發新推播；沿用編輯原通知。
- schema 變更：不新增欄位或資料表。

## Decisions

### 併入目標：同話題最新一則 24 小時內送出的未結案建議

同一 chat 與正規化 thread key 中，`status = 'sent'`、未 dismissed、未 resolved、`reeval_watermark` 非空、`sent_at` 在 tick 時間前 24 小時內的建議裡，取 `sent_at` 最新的一則為**併入目標**。24 小時與既有選取視窗一致（再判斷也只讀得到 24 小時內紀錄）。替代方案「不設時限」會讓 DM 裡數天前的舊建議吞掉所有新話題，捨棄。

### 未送出批次佔住話題

同話題存在 `pending_analysis` 或 `ready` 批次時，該話題本 tick 不建立新批次。這些 inbound 留到該批次送出後，由再判斷處理（其 id 大於該批次的 watermark）。未送出批次 24 小時後依既有規則 expired，佔住即解除。

### inbound 觸發再判斷，結果決定所有權

- 觸發條件擴充：併入目標的觸發紀錄 = 同話題、`message_id` 大於 watermark 的 outbound，**或**非空文字 inbound。非併入目標的未結案建議維持只由 outbound 觸發。
- 再判斷結果新增 `separate`：新訊息是與該建議無關的另一件事。
- `update`／`resolved`：在同一交易內把觸發的 inbound 寫入 `inbox_advice_inputs`（歸屬該建議，`INSERT OR IGNORE`），watermark 前進到最高觸發 id。
- `separate`：建議內容與通知不變，watermark 前進到最高觸發 id，inbound **不**取得所有權。
- 三次失敗耗盡：沿用既有行為（watermark 前進、內容不變），inbound 不取得所有權。

### 新批次選取規則

話題有併入目標時，未指派 inbound 只有 `message_id <= 併入目標 watermark` 才可進新批次；大於 watermark 者保留給再判斷。因此 `separate` 與耗盡後釋放的 inbound 會在下一 tick 正常成批。話題沒有併入目標也沒有未送出批次時，行為與現行相同。

### 跨話題語意去重：`duplicate` 決策

- 初次分析輸入附上**未結案建議清單**：`ready`，或 `sent` 且未 dismissed／resolved、`sent_at` 在 7 天內的建議，依建立時間取最新 10 則（估計值，未量測；以實際 prompt 長度觀察調整）。每則一行：建議 id、來源 chat／topic 標題、`summary` 截至 200 字。清單放在獨立的 `<OPEN_SUGGESTIONS>` 區塊並標為參考資料。清單為空時省略此區塊。
- 分析器 decision 可為 `skip`、`suggest`、`duplicate`。`duplicate` 必須帶 `duplicate_of`（整數，須在本次清單內），其餘欄位比照 skip 為空。
- `duplicate` 合法時：批次記為 ignored（沿用 `record_analysis_skip`），以 tracing 記錄 batch id 與 duplicate_of，不送達。`duplicate_of` 缺漏或不在清單：視為分析失敗，走既有重試。
- 替代方案「另加欄位保存 duplicate_of」需 schema 變更，本次捨棄。

## Implementation Contract

**In scope（`src/inbox/advice.rs`、`src/inbox/advice_store.rs`）：**

1. 新批次選取：依「併入目標」與「未送出批次佔住」規則過濾 inbound；未受影響的話題輸出與現行一致。
2. 再判斷：併入目標由 inbound 或 outbound 觸發；輸入的「觸發訊息」段落包含觸發的 inbound 與 outbound；prompt 改為描述「來源話題有新訊息（operator 回覆或對方追加）」，decision 為 `resolved`／`update`／`separate`；`separate` 其餘欄位必須為空。
3. 所有權：`update`／`resolved` 提交時同交易寫入觸發 inbound 的來源所有權；`separate`、耗盡不寫入。dismiss 與再判斷並行時，維持「dismiss 勝出、結果丟棄、不寫所有權」。
4. 初次分析：prompt 帶未結案建議清單；`AdviceDecision` 新增 `Duplicate`，結果新增選填 `duplicate_of`；驗證需接收本次清單的 id 集合。
5. 回傳 `duplicate` 的批次為 ignored，主場不收訊息。

**驗收（以 `cargo test --lib` 中新增測試驗證）：**

- 併入目標存在時，對方新 inbound 不產生新批次，並觸發該建議再判斷；結果 update 時通知被編輯、inbound 歸屬該建議。
- 再判斷 `separate` 後，下一 tick 這些 inbound 形成新批次。
- 併入目標 `sent_at` 超過 24 小時時，新 inbound 照常成批。
- 同話題有 `pending_analysis` 或 `ready` 批次時不建立新批次。
- 初次分析 `duplicate` 且 id 在清單內 → ignored、無送達；id 不在清單 → 分析失敗。
- 既有 Advice 測試全數通過（其中「只有 inbound 時不再判斷」的案例依新規格改寫）。

**Out of scope：** Digest 候選、console／HTTP API 呈現、schema、主場新推播。

## Risks / Trade-offs

- [inbound 觸發的 update 只編輯原通知，Telegram 不會再推播，使用者可能沒注意到內容更新] → 本次接受；若實際使用不足，另案加「有新進展」提示。
- [再判斷誤判 `update`，把另一件事併進舊建議] → prompt 明列 `separate` 的判準；最壞情況等同於建議內容被更新，原通知仍在。
- [模型誤判 `duplicate` 吞掉真正的新事項] → `duplicate_of` 必須在清單內；ignored 批次保留 30 天可追查；log 記錄 duplicate_of。
- [再判斷次數增加，每 tick 上限仍為 3] → 沿用 `MAX_REEVAL_PER_TICK`；未處理到的留待下一 tick（watermark 未前進，inbound 仍被保留）。

## Migration Plan

無 schema 變更。上線前備份 `telebrain.db`、`-wal`、`-shm`，重啟後生效。回滾：還原程式即可；新增的來源所有權列為一般 `inbox_advice_inputs` 列，舊程式可正常讀取。

## Open Questions

無。
