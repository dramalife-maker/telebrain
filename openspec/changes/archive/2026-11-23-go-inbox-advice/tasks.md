## 1. 資料

- [x] 1.0 先在 go-rewrite `git merge main`（取得第十批 3cc1913 與 test-tick-triggers）。落實 Requirement「Untrusted inbox content never reaches an ungated agent」：在 agent 層提供「此後端是否尊重權限閘門」的判斷（codex headless 為否），digest 分類器、`mcp_agent` 目的地，以及本份與 `go-inbox-advice-thread` 的 advice 分析、重新評估、討論回合在啟動前檢查，不尊重閘門時不啟動行程、回明確錯誤並寫入該操作原有的失敗紀錄；`destinationGate` 改為以伺服器名稱精確比對。驗證：以假後端（標記為不尊重閘門）測試分類器、`mcp_agent`、advice 分析都拒絕且未啟動行程；前綴名稱伺服器的工具被拒。
- [x] 1.1 [after: 1.0] 落實 Requirement「Advice tables are migrated from Rust data」：依 `docs/design/go-inbox-db.md` 第 6.2–6.4 節實作 M-B（`DependsOn` M-A）。驗證：Rust 格式 fixture（UTC 無時區、ready 無 result、sent 無 message id、dismissed 與 resolved 並存、孤兒 inputs／messages、重複討論訊息、非數字 thread key、重複 sent）測試轉換、前置檢查中止、高水位保留、重跑為 no-op、`foreign_key_check` 無輸出；在 telebrain-go `telebrain.db` 暫存副本上驗證（用完即刪）。
- [x] 1.2 [after: 1.1] 落實 Requirement「Advice state writes are conditional」：依第 6.1 節實作 advice repository 的條件式 UPDATE、一次過期、`create_batch` 的 `ON CONFLICT DO NOTHING`、`accept_advice` 補寫 `todo_ref`。驗證：決定性測試「分析進行中被過期，結果寫回 0 列且不送出」（假 agent 阻塞在分析中）、「送達成功後 expire 不覆蓋」、dismiss 與 resolve 不並存、重複建立批次只有一筆持有。

## 2. 流程

- [x] 2.1 [after: 1.2] 落實 Requirement「Proactive advice parity」的分析與送達：對照 Rust 版 `src/inbox/advice.rs`、`advice_agent.rs`，實作 opt-in、分析範圍、隔離分析與結構化建議、重試與到期、依序送主場、來源標籤、語言與證據邊界、未信任參考資料；背景 tick 與 `TELEBRAIN_TEST_TICK_TRIGGERS` 的 advice 路由呼叫同一函式（路徑照 README；若一號的 `test-tick-triggers` 尚未 commit，路由先依 spec 實作並在回報註明）。驗證：單元測試以可注入時鐘與假 agent 涵蓋重試上限、到期、依序送達；第九批對應測試對 Go 執行檔通過。
- [x] 2.2 [after: 2.1] 落實同一 Requirement 的重新評估與去重：送出後重新評估、只有對方訊息不結案、結案離開、對方追問通知、主題群組持有 inbound，規則對照 `.claude/docs/problems/advice-duplicates.md` 三輪最終結果與 Rust 實作。驗證：第九批 `OperatorReplyResolves`、`InboundOnlyCannotResolve`、`CounterpartProgressPing`、`TopicGroupHoldsInbound` 對 Go 執行檔通過。
- [x] 2.3 [after: 2.1] Telegram 加入待辦按鈕接 todo destination sink、按鈕授權、digest 排除 advice 持有的來源、`GET /api/inbox` 回傳 advice。驗證：`TelegramTodoButton`、`Test_Inbox_TodoDestination_*` 對 Go 執行檔通過；digest 排除的單元測試。

## 3. 整體驗證

- [x] 3.1 [after: 2.2, 2.3] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到九批（建議討論三項除外，屬 `go-inbox-advice-thread`）以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
