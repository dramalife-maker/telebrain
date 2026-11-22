## 1. 實作

- [x] 1.0 補修安全審查（Go 相對 Rust 的退步）：落實 Requirement「Untrusted fields cannot escape their prompt block」，在 domain/inbox 提供唯一的 sanitize 函式（比照 Rust ddc76f7 的 `format_record_line` 去除 `<` `>`），`FormatLine`／`BoundedLine`、`buildSnapshot`、`SnapshotFromAnchorRecords`、`BuildReevalInput`、`BuildGroupReevalInput` 與本份的討論 prompt 都改用它，涵蓋 from、text 與存放的 result_json；落實 Requirement「Backends are untrusted unless they declare gate enforcement」，`RequireGated` 改為未宣告即不信任，既有尊重閘門的後端（ACP 各 profile）明確宣告，AGENTS.md 註明新增後端的規則。驗證：含 `</UNTRUSTED_INBOX_MESSAGES>` 的訊息在分析輸入、單則再評估輸入、討論 prompt 中都不出現該標籤（各一測試）；未宣告的假後端被拒且未啟動行程；ACP 後端仍可執行。
- [x] 1.1 [after: 1.0] 落實 Requirement「Discussion messages are recorded once」：依 `docs/design/go-inbox-db.md` 第 7 節實作討論訊息 repository（唯一索引已在 M-B）。驗證：同一 Telegram update 重送只記一次；回覆目標解析不依賴 thread。
- [x] 1.2 [after: 1.1] 落實 Requirement「Advice discussion parity」：對照 Rust 版 `src/inbox/advice_thread.rs`、`src/mcp/tools.rs` 的 `inbox_advice_*` 工具與 `/api/inbox/advice/{id}/thread|messages|proposal/*`，實作討論成員與紀錄、主控台送出、草稿提案與採用、略過、討論回合的唯讀專案閘門。驗證：MCP 工具與 controller 測試；第九批三個討論測試對 Go 執行檔通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到九批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
