## Context

Inbox digest 的排程、JSONL 擷取、候選／summary／confirm 純函式與單元測試已存在；`run_forever` 到期後卻只執行 stub closure（打 log 並 `save_last_digest_end`）。既有 bot callback 只服務 `ChatAdapter::ask` 的 oneshot，尚未處理 inbox 確認按鈕。MCP 僅有 `inbox_schedule_get`／`set`，缺少規格要求的 summary 讀取工具。

相關既有規格：`inbox-digest`（行為契約）、`inbox-capture`（JSONL 來源）、`telegram-user-client`（session 閘門與名稱解析）。

## Goals / Non-Goals

**Goals:**

- 到期後真正執行：讀視窗 → 缺名補齊 → 候選分析 → 寫 summary → 主場確認清單
- 確認按鈕寫本地 mytodo／標記 status，冪等且不走 Notion
- 分析失敗通知主場，且不污染 JSONL status
- 補上 `inbox_summary_get` MCP
- 模型判定不注入日常 brain session transcript

**Non-Goals:**

- 改 digest 時刻演算法、白名單、擷取規則
- 即時每則訊息自動 mytodo
- Notion／`create_task` 分流
- 語音轉寫、看圖、下載媒體
- 把 digest 做成使用者可見的 `schedules` 列
- 重做已通過的 candidates／confirm／summary 單元契約（只接線與補缺口）

## Decisions

### Digest orchestrator 集中在 pipeline，runtime 只負責排程與 DI

`tick_inbox`／`run_forever` 保留到期判定與 `last_digest_end` 持久化；到期時呼叫 `run_digest_pipeline(...)`（可放在 `src/inbox/pipeline.rs` 或擴充 `digest.rs`），傳入：視窗、`InboxConfig`、`SchedulerConfig`、inbox 根目錄、`RequestClassifier`、`TitleResolver`、主場通知／送確認的 sink、以及寫 mytodo 的 callback。

替代：把全部邏輯塞進 `run_forever` closure——拒絕，難測且依賴爆炸。

### 視窗 JSONL：掃描 chats 目錄、依 date 落入 `[period_start, period_end]`

新增（或擴充 store）讀取函式：列出 `inbox/chats/*.jsonl`，解析列後過濾 `date` 落在 digest 視窗（含端點語意與既有 `due_digest_window` 一致）。白名單已在 capture 階段生效；digest 不再二次過濾 chat id，但只處理實際存在的檔案。

替代：digest 再查一次白名單——可做但非必要；本 change 以檔案存在為準。

### 模型判定：獨立 ephemeral 分類路徑，實作 `RequestClassifier`

實作生產用 `RequestClassifier`：對每則（或批次快取後逐則查）候選候選 inbound 呼叫獨立 agent／completion（既有 ACP worker profile 的短生命週期 session，或同等輕量路徑），system／user prompt 固定要求回傳是否為請求／任務。**禁止**把 inbox 原文 append 進使用者正在聊的 brain session。

分類呼叫失敗 → 整輪 `AnalysisFailed`：不寫 mytodo、不改 status、不更新 `last_digest_end`（或依現有 `tick_inbox`：只有 `Ran` 才存 end——維持此語意）、主場送失敗通知。

時段摘要 `overview`：第一版可用結構化模板組出 2–6 句（涵蓋該 thread 訊息量、候選數、代表性 excerpt），不強制第二次模型呼叫；若實作時已有批次模型輸出含 overview，可直接採用。

替代：啟發式關鍵字——拒絕作為唯一生產路徑（規格要求 model judgment）。替代：注入 live brain——拒絕（archived design 已否決）。

### 缺名補齊：接既有 `TitleResolver` + `NameCache`

pipeline 開頭呼叫 `resolve_missing_titles`；生產 `TitleResolver` 透過 user-client／receive hub 可取得的 peer／topic 查詢。失敗 fallback id 字串。快取檔位置沿用既有 names 模組約定（若尚無持久化檔，本 change 可先用記憶體快取 + 可選寫入 inbox 根下快取檔）。

### 確認清單：bot 主場 fire-and-forget + 持久 callback，不走 `ask` oneshot

確認訊息可長時間等待運算子按按鈕，故**不**使用 `ChatAdapter::ask`（超時會丟 pending）。改為：

1. 組 `confirm_message_header` + `format_confirm_entry` 正文
2. 每候選附 inline「進 todo」「略過」，`callback_data` 使用穩定前綴（例如 `inbox:add:<chat_id>:<thread_key>:<message_id>`／`inbox:dismiss:...`，長度遵守 Telegram 64-byte 限制；必要時用短 token 對照表）
3. `TelegramAdapter::handle_callback` 辨識 `inbox:` 前綴後呼叫 `confirm_add`／`confirm_dismiss`；`add` 的 mytodo 寫入走既有本地 todo store（與 MCP `mytodo_add` 同一後端）
4. 冪等：已 captured／dismissed 不重複寫 todo

主場目的地：`chat.hello_destination()`（與既有告警／hello 一致）。

替代：複用 `ask` 長 timeout——拒絕，digest 確認不是同步問答。

### Summary MCP：`inbox_summary_get`

新增 MCP tool：參數含 `chat_id`、`thread_id`（可空／`_`）、`period_id`；成功回傳檔案 UTF-8 正文，找不到回清晰錯誤字串。不自動寫入 brain transcript。

### `last_digest_end` 僅在管線成功 `Ran` 後寫入

維持 `tick_inbox` 現況：`run_digest`／pipeline 回 `Ran` 才 `save_last_digest_end`。`AnalysisFailed` 與 inactive 不推進，以便修復後重試同一視窗。Stub 移除後，空視窗（無 JSONL 活動）仍算成功 `Ran`（寫空／無 summary 亦可，但須明確：有活動的 thread 才寫 summary；零候選仍可送或不送確認——決策：零候選不送確認清單，仍 `Ran` 並推進 last end）。

## Implementation Contract

**Behavior**

- 設定時刻到期且 session 有效時，運算子最終能在 bot 主場看到確認清單（有候選時），或在分析失敗時看到失敗通知；不再只看到 stub log。
- 按下「進 todo」產生本地個人 todo（`[inbox]` 多行模板）並標記 `captured`；「略過」標記 `dismissed`；重複按不重複建 todo。
- Summary 檔寫在 `<data_dir>/.brain/inbox/summaries/...`；`inbox_summary_get` 可讀回。

**Interface / data shape**

- Orchestrator：`run_digest_pipeline`（名稱可微調）輸入含 `DigestWindow`、設定、路徑、classifier／resolver／sinks；輸出 `DigestOutcome`。
- Callback：`inbox:add|dismiss:...`（或短 token map）→ `confirm_add`／`confirm_dismiss`。
- MCP：`inbox_summary_get(chat_id, thread_id?, period_id) -> String`。

**Failure modes**

- 無 session／未到期：既有 no-op。
- 分類失敗：`AnalysisFailed`、主場通知、JSONL status 不變、`last_digest_end` 不推進。
- Title 解析失敗：id fallback，不中止。
- Callback 資料損壞／找不到列：answer callback、不崩潰、可選簡短提示。

**Acceptance criteria**

- 單元／整合測試覆蓋：到期觸發後會呼叫 pipeline（不再是 stub-only）；有候選時確認訊息前綴正確；add／dismiss 冪等；分析失敗通知且不改 JSONL；`inbox_summary_get` 讀得到剛寫的 summary。
- `cargo test` 相關 inbox／mcp／chat callback 測試通過。
- 日誌不再出現「管線 body 由後續接線填實」作為成功路徑。

**Scope boundaries**

- In：接線 orchestrator、classifier 實作、主場送訊與 inbox callback、summary MCP、必要的 JSONL 視窗讀取、DI 調整（`main`／`run_forever` 注入 bot／todo／resolver）。
- Out：capture／whitelist／schedule 演算法改動、Notion、媒體理解、settings UI 大改。

## Risks / Trade-offs

- [Ephemeral 模型呼叫成本／延遲] → 僅對通過「未回覆」過濾的 inbound 呼叫；失敗整輪重試下一 poll 週期
- [Telegram callback_data 64-byte 限制] → 短前綴 + 必要時 sidecar token map（inbox 根或記憶體+檔）
- [Confirm 與 `ask` callback 共用 handler] → 明確前綴分流，避免誤吃 oneshot pending
- [空視窗仍推進 last_digest_end] → 避免卡在同一時刻重複空轉；文件化於 design／測試

## Migration Plan

- 部署後下一個設定時刻起自動走新管線；既有 JSONL／`last_digest_end` 相容。
- 回滾：還原 stub 接線即可；不需 DB migration。

## Open Questions

- 生產 `RequestClassifier` 具體綁定哪個 agent profile／CLI（沿用 worker 預設 vs 固定輕量 profile）——實作時選專案既有可啟動的最短路徑，並在程式註解標明 profile 名稱約束。
