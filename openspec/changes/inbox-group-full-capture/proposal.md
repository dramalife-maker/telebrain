## Why

白名單群組現在只收 @擁有者、回覆擁有者或提到別名的訊息，其他對話一律丟掉。擁有者要兩件事：沒點名他但跟他有關的事也能被看到，群組裡在聊什麼也能存下來當背景知識。

## What Changes

- 白名單群組的訊息全部收進收件匣，點名擁有者的照舊標記（`to_owner`），紀錄加上 `group` 標記是群組訊息。別名改成只標記、不再決定收不收。
- 沒點名擁有者的群組訊息先篩再分析：每次建議 tick 最多 3 回合，每回合一個話題最多 20 則，用分析 agent 判斷是否跟擁有者有關；判斷結果存起來，相關的才當建議分析與重新評估的錨點，其他只當上下文。
- 摘要分類只看私訊和點名擁有者的群組訊息，別人之間的請求不會變成擁有者的候選待辦。
- 摘要檔的「其他動態」對有群組訊息的話題寫一段 AI 整理的內容摘要（隔離分析回合），大腦可用新的 `inbox_summary_list` 找到摘要檔、用 `inbox_summary_get` 讀。
- 新增兩種 AI 用量種類：建議初篩、收件匣內容摘要。
- **BREAKING**：沒點名擁有者的群組訊息現在會寫進收件匣 JSONL。

## Impact

- Affected specs: inbox-capture, go-inbox-capture, inbox-proactive-advice, inbox-digest
- Affected code: `domain/inbox/{capture,record,advice_screen,digest_content}.go`, `domain/agent/run.go`, `domain/usage/label.go`, `services/inbox/{advice,advice_reeval,advice_screen,advice_agent,classifier,digest,summary}.go`, `database/repository/inbox_screen.go`, `cmd/rdbms/migrate`, `cmd/server/providers.go`, `services/mcp/{server,inbox_tools}.go`, `contract-tests/inbox_capture_test.go`, `docs/subsystems/{inbox,inbox-advice,mcp}.md`, `CHANGELOG.md`
