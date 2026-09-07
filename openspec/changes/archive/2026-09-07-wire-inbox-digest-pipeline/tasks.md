<!--
Each task: behavior/contract + verification. File paths are locators only.
tdd: true — 先寫失敗測試再實作。
-->

## 1. 視窗讀取與 orchestrator 骨架

- [x] 1.1 依 Decision「視窗 JSONL：掃描 chats 目錄、依 date 落入 `[period_start, period_end]`」：提供讀取函式，回傳落在 digest 視窗內的 `InboxRecord` 列；驗證：單元測試對多 chat JSONL 只留下視窗內列、視窗外列被排除
- [x] 1.2 依 Decision「Digest orchestrator 集中在 pipeline，runtime 只負責排程與 DI」與 Requirement「Scheduled digest body runs the full secretary pipeline」：新增 `run_digest_pipeline`（名稱可微調），以注入的 classifier／resolver／sinks 編排讀取→補名→分析→summary→確認；驗證：先寫失敗整合測試「Due digest with candidates performs analysis summary and confirm」（mock classifier／sink），再實作至通過
- [x] 1.3 依 Decision「`last_digest_end` 僅在管線成功 `Ran` 後寫入」與 Scenario「Due digest with no candidates advances without confirm list」：零候選回 `Ran`、不呼叫確認 sink、仍推進 last end；`AnalysisFailed` 不推進；驗證：對應單元測試覆蓋 Ran／AnalysisFailed 與 last-end 檔內容

## 2. 缺名與模型判定接線

- [x] 2.1 依 Decision「缺名補齊：接既有 `TitleResolver` + `NameCache`」：pipeline 開頭呼叫 `resolve_missing_titles`，失敗用 id fallback；驗證：既有 Missing group title／Title resolution failure 場景在 pipeline 整合測試中仍成立
- [x] 2.2 依 Decision「模型判定：獨立 ephemeral 分類路徑，實作 `RequestClassifier`」：提供生產用 classifier（短生命週期 agent／completion，不注入 live brain transcript）；驗證：單元測試 mock 失敗路徑得到 `AnalysisFailed`；另有測試或註解斷言呼叫不經過日常 brain session API

## 3. Summary、確認訊息與 MCP

- [x] 3.1 依 Requirement「Scheduled digest body runs the full secretary pipeline」：有活動的 `(chat_id, thread_id)` 寫出 period summary（路徑與區塊符合既有 summary 模組）；驗證：Summary file created for a DM or General thread（或同等 pipeline 測試）通過
- [x] 3.2 依 Decision「確認清單：bot 主場 fire-and-forget + 持久 callback，不走 `ask` oneshot」：有候選時組 header／entries 並經 sink 送到 `hello_destination`；零候選不送；驗證：Confirm list is delivered on bot home、Due digest with no candidates advances without confirm list
- [x] 3.3 依 Decision「Summary MCP：`inbox_summary_get`」與 Requirement「Operators retrieve period summaries through inbox_summary_get」：新增 MCP tool，成功回正文、缺檔回 not-found、不自動注入 brain transcript；驗證：MCP get returns existing summary text、MCP get reports missing summary 測試

## 4. Bot inbox callback 與應用接線

- [x] 4.1 依 Requirement「Inbox confirmation callbacks are independent of ask timeouts」：callback handler 辨識 inbox 前綴，add／dismiss 走 `confirm_add`／`confirm_dismiss` 與本地 mytodo，不消費 `ask` pending；驗證：Add callback writes mytodo without ask session、Dismiss callback marks dismissed without todo、Ask and inbox callbacks do not cross-consume
- [x] 4.2 將 `run_forever`／`main` 注入 bot 主場 sink、todo 寫入、TitleResolver、RequestClassifier，移除 stub log 成功路徑；驗證：日誌成功路徑不再出現「管線 body 由後續接線填實」；`cargo test` 相關模組通過；手動煙測可選（有 session 時到期或強制觸發）
