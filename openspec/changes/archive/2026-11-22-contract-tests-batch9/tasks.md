## 1. harness 擴充

- [x] 1.1 為 Requirement「Ninth scenario batch for proactive advice, advice discussion and todo destination」擴充 harness：先讀 proposal 列出的三個 capability spec、`.claude/docs/problems/advice-duplicates.md`，以及 Rust 版 `src/inbox/`（advice、advice_store、advice_agent、advice_thread、actions、sink）與 `src/settings/handlers.rs` 的 `/api/inbox/advice*`；假 agent 可依腳本回應分析、重新評估、討論回合與失敗；harness 提供讀取建議批次與討論訊息的輔助；沿用第七批的假外部 MCP 伺服器作為 `mcp_agent` 目的地。驗證：harness 單元測試涵蓋新腳本與輔助；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第九批情境

- [x] 2.1 [after: 1.1] 主動建議：`inbox-proactive-advice`（opt-in、分析範圍、結構化建議、批次所有權、重試與到期、送達主場、直接回覆恢復討論、來源標籤、語言與證據邊界、送出後重新評估、主場通知、結案離開、未信任參考資料、只有對方訊息不結案、對方追問通知、Telegram 加入待辦、按鈕授權）。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 2.1] 建議討論：`inbox-advice-thread` 全部。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 1.1] 待辦目的地：`inbox-todo-destination` 全部。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.2, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到九批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（go-rewrite HEAD，`git archive` 匯出建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第九批在 Go 版失敗的清單（預期全部）；確認未讀寫正式 telebrain.db 與正式 `.brain/`、只連 loopback；README 更新（含略過的情境）。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
