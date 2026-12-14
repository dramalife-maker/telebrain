# Problem Records

反覆出現、修超過一輪的問題。每份記錄每一輪的假設、改動、預期與實際結果；新一輪開規格前先讀對應記錄。由 pm1 維護。

| 狀態 | 問題 | 輪數 | 檔案 |
|------|------|------|------|
| 處理中 | 不可信回合閘門缺口：Claude Code 不徵詢就讀檔、執行指令 | 1 | [untrusted-turn-gate-gaps.md](untrusted-turn-gate-gaps.md) |
| 觀察中 | 私訊照片下載失敗（某一個私訊對象） | 2 | [userclient-dm-photo-download.md](userclient-dm-photo-download.md) |
| 已解決 | Mini App 登入限流的 key 被後續請求覆寫 | 1 | [miniapp-limiter-key-overwrite.md](miniapp-limiter-key-overwrite.md) |
| 觀察中 | 主動建議／收件匣重複出現 | 3 | [advice-duplicates.md](advice-duplicates.md) |
| 已解決 | Go 版 SetupInbox_Save 契約測試等待條件 | 1 | [go-setup-inbox-save-test-race.md](go-setup-inbox-save-test-race.md) |
| 已解決 | 系統匣版點兩下沒反應（cobra mousetrap） | 1 | [desktop-double-click-no-start.md](desktop-double-click-no-start.md) |
| 已解決 | Go 版 Supervisor_StartsTheInboxAfterTelegram 取消時序 | 1 | [go-supervisor-inbox-test-cancel.md](go-supervisor-inbox-test-cancel.md) |
| 已解決 | test-views 待辦畫面重繪時序（右鍵選單、dialog 版面） | 1 | [views-todos-rerender-flaky.md](views-todos-rerender-flaky.md) |
| 觀察中 | Go 版收件匣群組重新評估反覆解析失敗 | 1 | [go-advice-group-reeval-parse.md](go-advice-group-reeval-parse.md) |
| 已解決 | Go 版 Heartbeat_MissingFile_Skips 啟動順序競態 | 1 | [go-heartbeat-tick-attach-race.md](go-heartbeat-tick-attach-race.md) |
| 觀察中 | Go 版 Inbox_Advice_TelegramTodoButton 偶發逾時 | 0 | [go-advice-todo-button-flaky.md](go-advice-todo-button-flaky.md) |
| 已解決 | Go 版主動建議「先送後記」讀取時間窗 | 2 | [go-advice-send-then-record.md](go-advice-send-then-record.md) |
| 已解決 | Go 版 Task_ExtractionFallback 契約測試偶發失敗（復發） | 2 | [go-task-extraction-fallback-flaky.md](go-task-extraction-fallback-flaky.md) |
| 已解決 | Go 版 FreshSessionReceivesLayers 契約測試偶發失敗 | 1 | [go-fresh-session-layers-flaky.md](go-fresh-session-layers-flaky.md) |
