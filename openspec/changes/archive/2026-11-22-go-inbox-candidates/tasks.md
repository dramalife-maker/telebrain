## 1. 資料

- [x] 1.1 落實 Requirement「Candidate tables are migrated from Rust data」：依 `docs/design/go-inbox-db.md` 第 4.3 節以 `rebuildTable` 實作 M-A（schema、搬資料、前置檢查、索引），並在第一次啟動時把 `last_digest_end.utc` 匯入 `inbox_digest_state`（UTC 無時區轉 `+08:00`，只做一次）。驗證：以 Rust 格式 fixture（UTC 無時區、RFC3339、超長 text、`captured` 無 todo_ref、非數字 thread_key）測試轉換、前置檢查中止、重跑不變、`foreign_key_check` 無輸出；watermark 匯入只做一次的測試；在 telebrain-go `telebrain.db` 暫存副本上驗證（用完即刪）。
- [x] 1.2 [after: 1.1] 落實 Requirement「Candidate actions are claimed」：依第 4.1 節實作候選 repository 與 add／dismiss／restore 的條件式 UPDATE、5 分鐘租約、交易外呼叫 mytodo 目的地；DB 錯誤回傳。驗證：以決定性方式測試 add 進行中時 dismiss 被拒（假 sink 阻塞在呼叫中）、租約過期後可重新認領、完成時 claim 不符寫 0 列。

## 2. digest 與介面

- [x] 2.1 [after: 1.2] 落實 Requirement「Candidates are persisted before confirmation is sent」與「Digest and inbox API parity」的 digest 部分：對照 Rust 版 `src/inbox/`（runtime、pipeline、classifier、digest、summary、confirm、names）實作 digest、分類器嚴格解析、分期摘要、確認清單與回呼、排程；寫入順序依第 4.2 節；digest 順便清理過期候選。驗證：假 Bot API 拒收確認清單時候選仍可列出且不重送；upsert 不改既有 status／todo_ref／claim；分類器垃圾回答測試。
- [x] 2.2 [after: 2.1] 落實「Digest and inbox API parity」的介面部分：`inbox_schedule_get`、`inbox_schedule_set`、`inbox_summary_get`、`inbox_digest_run` 與 `/api/inbox` 列表與候選動作（含收件匣未啟用時的回應）。驗證：controller 與 MCP 工具測試；第八批 `Test_Inbox_Digest_*`、`Test_Inbox_API_*` 對 Go 執行檔通過。

- [x] 2.3 [after: 1.1] 接上 `go-inbox-capture` 留下的空缺：JSONL 保留期 `Prune` 由背景任務依 `raw_retention_days`／`processed_retention_days` 呼叫，「已處理」集合以 `InboxCandidateRepository.ListProcessed` 提供並接進 wire（M-A 之後的新 schema）；feed 模式下 user-client status 與 recent-dialogs 依 Rust 的 feed 行為回報（不以 session 檔判斷）。驗證：以可注入時鐘測試 prune 依保留期刪除且保留未處理列、已處理列依 processed 保留期刪除；feed 模式 status／recent-dialogs 測試。

## 3. 整體驗證

- [x] 3.1 [after: 2.2, 2.3] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到八批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
