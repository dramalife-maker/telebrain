## 1. 收訊

- [x] 1.1 `ShouldCapture` 收下白名單群組的每則訊息，`ToOwner` 照舊；`Record.Group` 由 `IsGroup` 寫入，`Record.Unaddressed()`。驗證：`domain/inbox` 表格測試、`services/inbox` capture 測試、契約測試 `Test_Inbox_Capture_WhitelistAndMention` 改為兩則都收、只有點名的有 `to_owner`。

## 2. 初篩（2026-12-22 由第 6 節取代）

- [x] 2.1 migration 新增 `inbox_screen_verdicts`，repository 列出、寫入、刪除 48 小時前的判斷。驗證：migration 測試（重跑不變、CHECK）、暫存資料庫 repository 測試。
- [x] 2.2 `domain/inbox` 初篩提示詞與回答解析；`AgentAdviceAnalyzer.Screen`（用量種類 `advice_screen`）。驗證：提示詞含 OWNER 區塊與 untrusted 區塊、解析漏號與重號。
- [x] 2.3 `AdviceRunner.screen`：每 tick 最多 3 回合、每回合一個話題最多 20 則與 10 則前文、漏號記為不相關、第三次失敗整批不相關、失敗不讓 tick 失敗。驗證：Requirement「Unaddressed group messages are screened before analysis」四個 Scenario 的測試。
- [x] 2.4 錨點與重新評估只看相關或點名的訊息；追蹤照舊。驗證：「Unaddressed chatter is context only」與群組重新評估不被閒聊觸發的測試。

## 3. 摘要

- [x] 3.1 摘要分類跳過沒點名的群組訊息。驗證：「Request between others in a group is not a candidate」。
- [x] 3.2 `AgentClassifier.SummarizeTopic`（`digest_summary`）與 `Digest.Summarizer`：群組話題寫「其他動態」、失敗寫（無）、同一 run 重跑不再問。驗證：兩個 Scenario 的測試。
- [x] 3.3 `inbox_summary_list` 與兩個摘要工具的說明。驗證：MCP 工具測試（排序、chat 篩選、上限、標題 sanitize）。

## 5. 審查後的修正（2026-12-21）

- [x] 5.1 自動詢問：建議擁有的訊息全是沒點名的群組訊息時不自動發問、不記嘗試。驗證：「Automatic asking needs a message addressed to the owner」兩個 Scenario、私訊不受影響、找不到紀錄時不送（假 sender）。
- [x] 5.2 初篩：只有讀不懂的回答計次；沒有回答的回合不計次，下次排在其他話題後面。驗證：三個新 Scenario，用注入錯誤的假 Screener。
- [x] 5.3 `inbox_summary_get` 用不可信區塊包住摘要。驗證：「Instruction in a group message stays inside the block」與找不到時的文字。
- [x] 5.4 更新 `docs/subsystems/{inbox,inbox-advice,mcp}.md` 與 `CHANGELOG.md`。驗證：`make test`、`make linter`、收件匣契約測試在 Windows 通過。

## 6. 沒點名的群組訊息只當上下文（2026-12-22）

- [x] 6.1 拿掉初篩（`Screener`、verdict repository、`advice_screen` 回合），migration `1798500000` 刪 `inbox_screen_verdicts`。驗證：migration 測試（刪表、重跑不變）。
- [x] 6.2 `WithLeadIns`：點名訊息帶進同一人 10 分鐘內最多 5 則與回覆的那則，快照標（同一人接著點名你），OWNER 區塊說明。驗證：domain 表格測試與「Message before a bare mention is taken in」「Replied message is taken in」。
- [x] 6.3 錨點與重新評估只看點名或被帶進來的訊息。驗證：「Unaddressed message alone is not analyzed」「Chatter does not wake a delivered suggestion」、自動詢問的兩個測試改用舊建議當前提。
- [x] 6.4 更新 `docs/subsystems/{inbox,inbox-advice}.md` 與 `CHANGELOG.md`。驗證：`make test`、`make linter`。

## 4. 收尾

- [x] 4.1 用量標籤、`cmd/server/providers.go` 接線、`docs/subsystems/{inbox,inbox-advice,mcp}.md`、`CHANGELOG.md`。驗證：`make test`、`make linter`。
- [ ] 4.2 擁有者實測：白名單群組的閒聊進收件匣、不出建議；先傳內容再單獨 @ 他時，內容一起進建議；摘要檔有「其他動態」；用量頁看到收件匣內容摘要。
